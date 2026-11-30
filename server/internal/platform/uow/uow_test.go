package uow

import (
	"context"
	"os"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestAfterCommitRollbackDoesNotRun(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not configured")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	called := false
	err = New(db).Do(context.Background(), func(ctx context.Context) error {
		AfterCommit(ctx, func() { called = true })
		return context.Canceled
	})
	if err == nil || called {
		t.Fatalf("rollback error=%v, hook_called=%v", err, called)
	}
}
