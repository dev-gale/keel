package database

import (
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"keel/server/internal/config"
	"keel/server/migrations"
)

func sqlLogger(cfg config.DatabaseConfig) gormlogger.Interface {
	logLevel := gormlogger.Warn
	if cfg.LogLevel == "info" {
		logLevel = gormlogger.Info
	}
	return gormlogger.New(log.New(os.Stderr, "", log.LstdFlags), gormlogger.Config{
		SlowThreshold: 200 * time.Millisecond, LogLevel: logLevel, ParameterizedQueries: true,
	})
}

func poolLifetime(cfg config.DatabaseConfig) time.Duration {
	lifetime := cfg.ConnMaxLifetime.Duration
	if lifetime == 0 {
		lifetime = time.Hour
	}
	return lifetime - time.Duration(rand.Int64N(int64(lifetime/10)+1))
}

func poolIdleTime(cfg config.DatabaseConfig) time.Duration {
	if cfg.ConnMaxIdleTime.Duration > 0 {
		return cfg.ConnMaxIdleTime.Duration
	}
	return 5 * time.Minute
}

func Open(cfg config.DatabaseConfig, _ bool) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DSN), &gorm.Config{
		Logger: sqlLogger(cfg), DisableAutomaticPing: true,
	})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	maxOpen := cfg.MaxOpenConns
	if maxOpen <= 0 {
		maxOpen = 20
	}
	sqlDB.SetMaxOpenConns(maxOpen)
	sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(poolLifetime(cfg))
	sqlDB.SetConnMaxIdleTime(poolIdleTime(cfg))
	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return db, nil
}

func Migrate(dsn string) error {
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("create migration source: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, dsn)
	if err != nil {
		return fmt.Errorf("create migrator: %w", err)
	}
	defer m.Close()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("run migrations: %w", err)
	}
	return nil
}
