package file

import (
	"fmt"
	"log/slog"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"keel/server/internal/config"
	"keel/server/internal/modules/basic/file/scanner"
	"keel/server/internal/modules/basic/file/storage"
	"keel/server/internal/platform/datascope"
)

// Module shares one file service between REST and the built-in jobs.
type Module struct {
	Service *Service
	Handler *Handler
}

func NewModule(db *gorm.DB, redisClient *redis.Client, scope *datascope.Resolver, storageCfg config.StorageConfig,
	scanCfg config.ScanningConfig, metrics Metrics, logger *slog.Logger,
) (Module, error) {
	store, err := storage.NewManager(storageCfg)
	if err != nil {
		return Module{}, err
	}
	engine, err := scanner.New(scanCfg)
	if err != nil {
		return Module{}, fmt.Errorf("create file scanner: %w", err)
	}
	service := NewService(NewGormRepository(db), NewStorageAdapter(store), NewScannerAdapter(engine), metrics, logger, Config{
		MaxUploadMB: int(storageCfg.MaxUploadMB), ScanEnabled: scanCfg.Enabled,
		InlineScan: scanCfg.InlineScan, ScanTimeout: scanCfg.Timeout.Duration,
		ScanBatch: scanCfg.BatchSize, MaxAttempts: scanCfg.MaxAttempts,
	})
	return Module{Service: service, Handler: NewHandler(service, scope, redisClient, int(storageCfg.MaxUploadMB))}, nil
}
