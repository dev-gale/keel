package storage

import (
	"context"
	"io"
	"time"
)

type Object struct {
	Key  string
	Size int64
	MIME string
}

type Provider interface {
	Name() string
	Bucket() string
	Put(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
	SignedURL(ctx context.Context, key string, expires time.Duration) (string, error)
}
