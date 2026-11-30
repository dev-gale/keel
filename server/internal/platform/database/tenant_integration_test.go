package database

import (
	"context"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"keel/server/internal/config"
)

func TestTenantRuntimePoolsEnforceRLS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	runtimeDSN := os.Getenv("TEST_RUNTIME_DATABASE_DSN")
	if dsn == "" || runtimeDSN == "" {
		t.Skip("TEST_DATABASE_DSN and TEST_RUNTIME_DATABASE_DSN are required")
	}
	control, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"GRANT USAGE ON SCHEMA public TO keel_runtime",
		"GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO keel_runtime",
		"GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO keel_runtime",
	} {
		if err := control.Exec(statement).Error; err != nil {
			t.Fatalf("grant runtime permissions: %v", err)
		}
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	tenantTwo := struct {
		ID   int64
		Code string
	}{Code: "rls_" + suffix}
	err = control.Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(`INSERT INTO sys_tenants (tenant_id, name, code, package_id, status) VALUES (1, ?, ?, 1, 'enabled') RETURNING id`,
			"RLS Tenant", tenantTwo.Code).Scan(&tenantTwo.ID).Error; err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE sys_tenants SET tenant_id = ? WHERE id = ?`, tenantTwo.ID, tenantTwo.ID).Error; err != nil {
			return err
		}
		for _, user := range []struct {
			tenant int64
			name   string
		}{
			{1, "rls_a_" + suffix},
			{tenantTwo.ID, "rls_b_" + suffix},
		} {
			if err := tx.Exec(`INSERT INTO sys_users (tenant_id, username, password_hash, nickname, status) VALUES (?, ?, 'hash', ?, 'enabled')`,
				user.tenant, user.name, user.name).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = control.Exec("DELETE FROM sys_users WHERE username IN ?", []string{"rls_a_" + suffix, "rls_b_" + suffix}).Error
		_ = control.Exec("DELETE FROM sys_tenants WHERE id = ?", tenantTwo.ID).Error
	})

	manager, err := NewTenantManager(config.DatabaseConfig{RuntimeDSN: runtimeDSN}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = manager.Close() })
	dbOne, err := manager.ForTenant(1)
	if err != nil {
		t.Fatal(err)
	}
	dbTwo, err := manager.ForTenant(tenantTwo.ID)
	if err != nil {
		t.Fatal(err)
	}
	var countOne, countTwo int64
	if err := dbOne.Raw("SELECT count(*) FROM sys_users WHERE username = ?", "rls_a_"+suffix).Scan(&countOne).Error; err != nil {
		t.Fatal(err)
	}
	if err := dbTwo.Raw("SELECT count(*) FROM sys_users WHERE username = ?", "rls_b_"+suffix).Scan(&countTwo).Error; err != nil {
		t.Fatal(err)
	}
	if countOne != 1 || countTwo != 1 {
		t.Fatalf("expected fixture visibility per tenant, got tenant1=%d tenant2=%d", countOne, countTwo)
	}
	var leaked int64
	if err := dbTwo.Raw("SELECT count(*) FROM sys_users WHERE username = ?", "rls_a_"+suffix).Scan(&leaked).Error; err != nil {
		t.Fatal(err)
	}
	if leaked != 0 {
		t.Fatalf("tenant2 can see tenant1 fixture")
	}
	crossInsert := dbOne.Exec(`INSERT INTO sys_users (tenant_id, username, password_hash, nickname, status) VALUES (?, ?, 'hash', 'cross', 'enabled')`,
		tenantTwo.ID, "cross_"+suffix)
	if crossInsert.Error == nil {
		t.Fatal("tenant runtime connection must reject cross-tenant inserts")
	}
	userRole := control.Exec(`INSERT INTO sys_user_roles (tenant_id, user_id, role_id) VALUES (?, ?, ?)`,
		tenantTwo.ID, 1, 1)
	if userRole.Error == nil {
		t.Fatal("composite tenant foreign keys must reject cross-tenant relations")
	}

	rawRuntime, err := gorm.Open(postgres.Open(runtimeDSN), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	var unsetCount int64
	if err := rawRuntime.Raw("SELECT count(*) FROM sys_users").Scan(&unsetCount).Error; err != nil {
		t.Fatal(err)
	}
	if unsetCount != 0 {
		t.Fatalf("runtime role without app.tenant_id must see zero rows, got %d", unsetCount)
	}

	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			db := dbOne
			expected := int64(1)
			if index%2 == 1 {
				db = dbTwo
			}
			for j := 0; j < 25; j++ {
				var count int64
				username := "rls_b_" + suffix
				if index%2 == 1 {
					username = "rls_b_" + suffix
				} else {
					username = "rls_a_" + suffix
				}
				if err := db.WithContext(context.Background()).Raw("SELECT count(*) FROM sys_users WHERE username = ?", username).Scan(&count).Error; err != nil {
					errs <- err
					return
				}
				if count != expected {
					errs <- fmt.Errorf("tenant pool leaked rows: got %d want %d", count, expected)
					return
				}
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}
