package database

import (
	"testing"

	"keel/server/internal/config"
)

func TestTenantPoolBudget(t *testing.T) {
	manager, err := NewTenantManager(config.DatabaseConfig{
		RuntimeDSN: "postgres://user@localhost/test", TenantMaxOpenConns: 2, TenantConnBudget: 2,
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Close() })
	first, release, err := manager.borrow(1)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := manager.borrow(2); err == nil {
		t.Error("borrowed pool was evicted")
	}
	release()
	second, release, err := manager.borrow(2)
	if err != nil {
		t.Fatal(err)
	}
	release()
	if first == second || len(manager.pools) != 1 || second.Stats().MaxOpenConnections != 2 {
		t.Fatalf("unexpected budget or pool reuse: %+v", second.Stats())
	}
}
