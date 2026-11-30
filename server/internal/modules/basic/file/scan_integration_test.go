package file

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"keel/server/internal/config"
	"keel/server/internal/modules/basic/file/storage"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/shared/apperror"
)

type stubScanner struct {
	result ScanResult
	err    error
}

type blockingScanner struct {
	started chan struct{}
	release chan struct{}
}

func (s blockingScanner) Name() string { return "blocking-stub" }
func (s blockingScanner) Scan(ctx context.Context, reader io.Reader, size int64) (ScanResult, error) {
	_, _ = io.Copy(io.Discard, reader)
	close(s.started)
	<-s.release
	return ScanResult{Status: ScanClean, Engine: "blocking-stub"}, nil
}

func (s stubScanner) Name() string { return "stub" }
func (s stubScanner) Scan(ctx context.Context, reader io.Reader, size int64) (ScanResult, error) {
	_, _ = io.Copy(io.Discard, reader)
	return s.result, s.err
}

func integrationService(t *testing.T, db *gorm.DB, root string, scanCfg config.ScanningConfig, stub Scanner) *Service {
	t.Helper()
	manager, err := storage.NewManager(config.StorageConfig{
		DefaultProvider: "local", LocalRoot: root, MaxUploadMB: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	return NewService(
		NewGormRepository(db), NewStorageAdapter(manager), stub, nil,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		Config{
			MaxUploadMB: 20, ScanEnabled: scanCfg.Enabled, InlineScan: scanCfg.InlineScan,
			ScanTimeout: scanCfg.Timeout.Duration, ScanBatch: scanCfg.BatchSize, MaxAttempts: scanCfg.MaxAttempts,
		},
	)
}

func createScanFixture(t *testing.T, db *gorm.DB, service *Service, content string, scanStatus string) *model.File {
	t.Helper()
	key := "integration/" + uuid.NewString() + ".txt"
	provider := service.store.Default()
	if err := provider.Put(context.Background(), key, bytes.NewBufferString(content), int64(len(content)), "text/plain"); err != nil {
		t.Fatal(err)
	}
	record := &model.File{
		TenantID: 1, Provider: provider.Name(), Bucket: provider.Bucket(), ObjectKey: key,
		OriginalName: "integration.txt", Extension: "txt", MIME: "text/plain", SizeBytes: int64(len(content)),
		SHA256: "integration", FileType: "document", Source: "user_upload", UploaderID: 1, Status: "active",
		ScanStatus: scanStatus,
	}
	if err := db.Create(record).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Unscoped().Delete(&model.File{}, record.ID).Error
		_ = provider.Delete(context.Background(), key)
	})
	return record
}

func TestFileScanStateMachineIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	scanCfg := config.ScanningConfig{
		Enabled: true, Timeout: config.Duration{Duration: 2 * time.Second}, MaxScanMB: 20,
		BatchSize: 5, MaxAttempts: 2,
	}

	t.Run("clean file becomes downloadable", func(t *testing.T) {
		service := integrationService(t, db, t.TempDir(), scanCfg, stubScanner{result: ScanResult{
			Status: ScanClean, Engine: "stub", SignatureVersion: "sig-1", Detail: "stream: OK",
		}})
		record := createScanFixture(t, db, service, "clean content", "pending_scan")
		if _, _, err := service.Open(context.Background(), 1, record.ID); apperror.As(err).Code != apperror.CodeConflict {
			t.Fatalf("pending file must not be downloadable: %v", err)
		}
		scanned, err := service.ScanFile(context.Background(), record.ID)
		if err != nil {
			t.Fatal(err)
		}
		if scanned.ScanStatus != "clean" || scanned.ScanSignatureVersion != "sig-1" {
			t.Fatalf("unexpected scan state: %#v", scanned)
		}
		_, reader, err := service.Open(context.Background(), 1, record.ID)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(reader)
		reader.Close()
		if string(data) != "clean content" {
			t.Fatalf("unexpected content: %q", data)
		}
	})

	t.Run("infected file remains blocked", func(t *testing.T) {
		service := integrationService(t, db, t.TempDir(), scanCfg, stubScanner{result: ScanResult{
			Status: ScanInfected, Engine: "stub", SignatureVersion: "sig-2", Detail: "Eicar-Test-Signature FOUND",
		}})
		record := createScanFixture(t, db, service, "eicar", "pending_scan")
		scanned, err := service.ScanFile(context.Background(), record.ID)
		if err != nil {
			t.Fatal(err)
		}
		if scanned.ScanStatus != "infected" {
			t.Fatalf("expected infected state: %#v", scanned)
		}
		if _, _, err := service.Open(context.Background(), 1, record.ID); apperror.As(err).Code != apperror.CodeConflict {
			t.Fatalf("infected file must be blocked: %v", err)
		}
	})

	t.Run("scanner failure retries then fails closed", func(t *testing.T) {
		service := integrationService(t, db, t.TempDir(), scanCfg, stubScanner{err: errors.New("scanner unavailable")})
		record := createScanFixture(t, db, service, "retry", "pending_scan")
		first, err := service.ScanFile(context.Background(), record.ID)
		if err == nil || first != nil {
			t.Fatal("expected first scan error")
		}
		var afterFirst model.File
		if err := db.First(&afterFirst, record.ID).Error; err != nil {
			t.Fatal(err)
		}
		if afterFirst.ScanStatus != "pending_scan" || afterFirst.ScanAttempts != 1 {
			t.Fatalf("unexpected retry state: %#v", afterFirst)
		}
		if _, err := service.ScanFile(context.Background(), record.ID); err == nil {
			t.Fatal("expected second scan error")
		}
		var afterSecond model.File
		if err := db.First(&afterSecond, record.ID).Error; err != nil {
			t.Fatal(err)
		}
		if afterSecond.ScanStatus != "failed" || afterSecond.ScanAttempts != 2 {
			t.Fatalf("expected failed closed state: %#v", afterSecond)
		}
	})
}

func TestConcurrentScansClaimOnlyOnce(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	stub := blockingScanner{started: make(chan struct{}), release: make(chan struct{})}
	service := integrationService(t, db, t.TempDir(), config.ScanningConfig{
		Enabled: true, Timeout: config.Duration{Duration: 5 * time.Second}, MaxScanMB: 20,
		BatchSize: 5, MaxAttempts: 2,
	}, stub)
	record := createScanFixture(t, db, service, "concurrent", "pending_scan")

	firstResult := make(chan error, 1)
	go func() {
		_, err := service.ScanFile(context.Background(), record.ID)
		firstResult <- err
	}()
	select {
	case <-stub.started:
	case <-time.After(2 * time.Second):
		t.Fatal("first scanner did not start")
	}
	if _, err := service.ScanFile(context.Background(), record.ID); !errors.Is(err, ErrNotPending) {
		t.Fatalf("second concurrent scan should not claim the file, got %v", err)
	}
	close(stub.release)
	if err := <-firstResult; err != nil {
		t.Fatal(err)
	}
}

func TestBulkRescanRequeuesAllActiveFiles(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	service := integrationService(t, db, t.TempDir(), config.ScanningConfig{
		Enabled: true, Timeout: config.Duration{Duration: 2 * time.Second}, MaxScanMB: 20,
		BatchSize: 5, MaxAttempts: 2,
	}, stubScanner{result: ScanResult{Status: ScanClean, Engine: "stub"}})
	first := createScanFixture(t, db, service, "bulk one", "clean")
	second := createScanFixture(t, db, service, "bulk two", "infected")
	queued, err := service.RescanAll(context.Background(), 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if queued < 2 {
		t.Fatalf("expected at least two files queued, got %d", queued)
	}
	for _, id := range []int64{first.ID, second.ID} {
		var record model.File
		if err := db.First(&record, id).Error; err != nil {
			t.Fatal(err)
		}
		if record.ScanStatus != "pending_scan" || record.ScanAttempts != 0 {
			t.Fatalf("file %d was not reset for rescan: %#v", id, record)
		}
	}
}
