package scanner

import (
	"context"
	"fmt"
	"io"
	"time"

	"keel/server/internal/config"
)

type Status string

const (
	StatusClean    Status = "clean"
	StatusInfected Status = "infected"
	StatusFailed   Status = "failed"
)

type Result struct {
	Status           Status
	Engine           string
	SignatureVersion string
	Detail           string
	Duration         time.Duration
}

type Scanner interface {
	Name() string
	Scan(ctx context.Context, reader io.Reader, size int64) (Result, error)
}

func New(cfg config.ScanningConfig) (Scanner, error) {
	switch cfg.Engine {
	case "clamav":
		return NewClamAV(cfg)
	case "noop":
		return Noop{}, nil
	default:
		return nil, fmt.Errorf("unsupported scanner engine %q", cfg.Engine)
	}
}

type Noop struct{}

func (Noop) Name() string { return "noop" }

func (Noop) Scan(ctx context.Context, reader io.Reader, size int64) (Result, error) {
	if _, err := io.Copy(io.Discard, reader); err != nil {
		return Result{}, err
	}
	return Result{Status: StatusClean, Engine: "noop", SignatureVersion: "development"}, nil
}
