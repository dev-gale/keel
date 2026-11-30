package outbox

import (
	"context"
	"os"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"keel/server/internal/platform/uow"
)

func TestEnqueueRollbackDoesNotPersist(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not configured")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.Exec(`CREATE TEMP TABLE outbox_events (
		id BIGSERIAL PRIMARY KEY, tenant_id BIGINT NOT NULL, kind TEXT NOT NULL,
		payload JSONB NOT NULL, attempts INTEGER NOT NULL, next_run_at TIMESTAMPTZ NOT NULL,
		done_at TIMESTAMPTZ, last_error TEXT, created_at TIMESTAMPTZ NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	repo := NewRepository(db)
	err = uow.New(db).Do(context.Background(), func(ctx context.Context) error {
		if err := repo.Enqueue(ctx, Event{TenantID: 1, Kind: AuthzReload, Payload: []byte(`{}`)}); err != nil {
			return err
		}
		return context.Canceled
	})
	if err == nil {
		t.Fatal("expected rollback error")
	}
	var count int64
	if err := db.Table("outbox_events").Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("expected rolled back outbox event, got %d", count)
	}
}
