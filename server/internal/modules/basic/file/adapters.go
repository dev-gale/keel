package file

import (
	"context"
	"io"

	"keel/server/internal/modules/basic/file/scanner"
	"keel/server/internal/modules/basic/file/storage"
)

// StorageAdapter adapts the configured storage manager to the ObjectStore port.
type StorageAdapter struct {
	manager *storage.Manager
}

func NewStorageAdapter(manager *storage.Manager) *StorageAdapter {
	return &StorageAdapter{manager: manager}
}

func (a *StorageAdapter) Default() StoredObject {
	return providerAdapter{a.manager.Default()}
}

func (a *StorageAdapter) Get(name string) (StoredObject, bool) {
	provider, ok := a.manager.Get(name)
	if !ok {
		return nil, false
	}
	return providerAdapter{provider}, true
}

type providerAdapter struct {
	provider storage.Provider
}

func (p providerAdapter) Name() string   { return p.provider.Name() }
func (p providerAdapter) Bucket() string { return p.provider.Bucket() }

func (p providerAdapter) Put(ctx context.Context, key string, reader io.Reader, size int64, contentTypes ...string) error {
	contentType := "application/octet-stream"
	if len(contentTypes) > 0 && contentTypes[0] != "" {
		contentType = contentTypes[0]
	}
	return p.provider.Put(ctx, key, reader, size, contentType)
}

func (p providerAdapter) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	return p.provider.Open(ctx, key)
}

func (p providerAdapter) Delete(ctx context.Context, key string) error {
	return p.provider.Delete(ctx, key)
}

// ScannerAdapter adapts the malware scanner to the Scanner port.
type ScannerAdapter struct {
	inner scanner.Scanner
}

func NewScannerAdapter(inner scanner.Scanner) *ScannerAdapter {
	return &ScannerAdapter{inner: inner}
}

func (a *ScannerAdapter) Name() string {
	if a.inner == nil {
		return "unavailable"
	}
	return a.inner.Name()
}

func (a *ScannerAdapter) Scan(ctx context.Context, reader io.Reader, size int64) (ScanResult, error) {
	result, err := a.inner.Scan(ctx, reader, size)
	if err != nil {
		return ScanResult{}, err
	}
	return ScanResult{
		Status: string(result.Status), Engine: result.Engine, Detail: result.Detail,
		SignatureVersion: result.SignatureVersion, Duration: result.Duration,
	}, nil
}
