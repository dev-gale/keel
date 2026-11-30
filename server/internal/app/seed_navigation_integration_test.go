package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"log/slog"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lib/pq"
	"gorm.io/gorm"

	"keel/server/internal/config"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
)

const seedNavigationMigration = "../../migrations/000015_seed_navigation"

func TestSeedNavigation(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_DSN")
	}
	base, err := url.Parse(dsn)
	if err != nil || (base.Scheme != "postgres" && base.Scheme != "postgresql") {
		t.Fatal("TEST_DATABASE_DSN must be a PostgreSQL URL")
	}
	forDatabase := func(name string) string {
		u := *base
		u.Path, u.RawPath = "/"+name, ""
		q := u.Query()
		q.Del("dbname")
		q.Del("database")
		u.RawQuery = q.Encode()
		return u.String()
	}
	admin, err := sql.Open("postgres", forDatabase("postgres"))
	if err != nil {
		t.Fatalf("open postgres maintenance database: %v", err)
	}
	defer admin.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := admin.PingContext(ctx); err != nil {
		t.Fatalf("connect to postgres maintenance database: %v", err)
	}
	name := "keel_seed_test_" + strings.ToLower(rand.Text())
	ident := pq.QuoteIdentifier(name)
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+ident+" TEMPLATE template0"); err != nil {
		t.Skipf("cannot create temporary database (requires CREATEDB): %v", err)
	}
	defer func() {
		dropCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(dropCtx, "DROP DATABASE "+ident); err != nil {
			t.Errorf("drop temporary database %s: %v", name, err)
		}
	}()

	newDSN := forDatabase(name)
	if err := database.Migrate(newDSN); err != nil {
		t.Fatalf("migrate temporary database: %v", err)
	}
	db, err := database.Open(config.DatabaseConfig{DSN: newDSN}, false)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close() // Close connections before dropping the database.

	t.Run("FreshMigrationAndSeed", func(t *testing.T) {
		// Leave the role absent for the grant subtest, which creates its own role.
		tx := beginSeedNavigationTx(t, db)
		defer tx.Rollback()
		cfg := &Config{Admin: config.AdminConfig{Username: "seed_test_admin", Password: "SeedNavigation@Test123"}}
		if err := seed(t.Context(), tx, cfg, slog.New(slog.DiscardHandler)); err != nil {
			t.Fatalf("seed temporary database: %v", err)
		}
		got := readSeedNavigationCounts(t, tx)
		if want := (seedNavigationCounts{APIs: 73, Menus: 51, Links: 71}); got != want {
			t.Fatalf("navigation counts = %+v, want %+v", got, want)
		}
		orphans := seedNavigationCount(t, tx, `
			SELECT count(*) FROM sys_menus m
			WHERE m.parent_id IS NOT NULL
			  AND NOT EXISTS (SELECT 1 FROM sys_menus p WHERE p.id = m.parent_id AND p.tenant_id = m.tenant_id)`)
		if orphans != 0 {
			t.Errorf("orphan menus = %d, want 0", orphans)
		}
		var icons []string
		if err := tx.Raw(`SELECT code FROM sys_menus
			WHERE tenant_id = 1 AND code IN ('ai_llms_txt', 'ai_skills', 'ai_mcp')
			  AND deleted_at IS NULL AND btrim(icon) <> '' ORDER BY code`).Scan(&icons).Error; err != nil {
			t.Fatal(err)
		}
		if want := []string{"ai_llms_txt", "ai_mcp", "ai_skills"}; !slices.Equal(icons, want) {
			t.Errorf("AI menus with icons = %v, want %v", icons, want)
		}
		t.Logf("fresh: %+v orphans=%d AI icons=%d", got, orphans, len(icons))
	})

	t.Run("UpIdempotent", func(t *testing.T) {
		before, after := replaySeedNavigation(t, db.WithContext(t.Context()), "up")
		t.Logf("up: %+v -> %+v", before, after)
	})

	t.Run("GrantSuperAdminMenus", func(t *testing.T) {
		tx := beginSeedNavigationTx(t, db)
		defer tx.Rollback()
		// Make the deleted-menu exclusion observable on both grant calls.
		softDeleteSeedNavigationMCP(t, tx)
		role := model.Role{Code: "super_admin", Name: "Super Admin", DataScope: "all", Status: "enabled"}
		role.TenantID = 1
		if err := tx.Create(&role).Error; err != nil {
			t.Fatal(err)
		}
		var want []int64
		if err := tx.Table("sys_menus").Where("tenant_id = ? AND deleted_at IS NULL", role.TenantID).
			Order("id").Pluck("id", &want).Error; err != nil {
			t.Fatal(err)
		}
		var counts [2]int
		for i := range counts {
			if err := grantSuperAdminMenus(tx); err != nil {
				t.Fatalf("grantSuperAdminMenus call %d: %v", i+1, err)
			}
			var got []int64
			if err := tx.Model(&model.RoleMenu{}).Where("tenant_id = ? AND role_id = ?", role.TenantID, role.ID).
				Order("menu_id").Pluck("menu_id", &got).Error; err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("call %d granted menu IDs = %v, want %v", i+1, got, want)
			}
			counts[i] = len(got)
		}
		t.Logf("grants: %d -> %d; active menus=%d", counts[0], counts[1], len(want))
	})

	t.Run("SoftDeleteNotResurrected", func(t *testing.T) {
		tx := beginSeedNavigationTx(t, db)
		defer tx.Rollback()
		softDeleteSeedNavigationMCP(t, tx)
		_, after := replaySeedNavigation(t, tx, "up")
		deleted := seedNavigationCount(t, tx, `SELECT count(*) FROM sys_menus
			WHERE tenant_id = 1 AND code = 'ai_mcp' AND deleted_at IS NOT NULL`)
		if deleted != 1 {
			t.Fatalf("soft-deleted ai_mcp rows = %d, want 1", deleted)
		}
		t.Logf("ai_mcp still soft-deleted; unchanged counts: %+v", after)
	})

	t.Run("DownNoOp", func(t *testing.T) {
		before, after := replaySeedNavigation(t, db.WithContext(t.Context()), "down")
		t.Logf("down: %+v -> %+v", before, after)
	})
}

type seedNavigationCounts struct {
	APIs  int64
	Menus int64
	Links int64
}

func readSeedNavigationCounts(t *testing.T, db *gorm.DB) seedNavigationCounts {
	t.Helper()
	var counts seedNavigationCounts
	if err := db.Raw(`SELECT (SELECT count(*) FROM sys_apis) AS apis,
		(SELECT count(*) FROM sys_menus) AS menus,
		(SELECT count(*) FROM sys_menu_apis) AS links`).Scan(&counts).Error; err != nil {
		t.Fatal(err)
	}
	return counts
}

func seedNavigationCount(t *testing.T, db *gorm.DB, query string) int64 {
	t.Helper()
	var count int64
	if err := db.Raw(query).Scan(&count).Error; err != nil {
		t.Fatal(err)
	}
	return count
}

func beginSeedNavigationTx(t *testing.T, db *gorm.DB) *gorm.DB {
	t.Helper()
	tx := db.WithContext(t.Context()).Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	return tx
}

func softDeleteSeedNavigationMCP(t *testing.T, db *gorm.DB) {
	t.Helper()
	result := db.Exec(`UPDATE sys_menus SET deleted_at = now()
		WHERE tenant_id = 1 AND code = 'ai_mcp' AND deleted_at IS NULL`)
	if result.Error != nil {
		t.Fatal(result.Error)
	}
	if result.RowsAffected != 1 {
		t.Fatalf("soft-deleted %d ai_mcp rows, want 1", result.RowsAffected)
	}
}

func replaySeedNavigation(t *testing.T, db *gorm.DB, direction string) (before, after seedNavigationCounts) {
	t.Helper()
	script, err := os.ReadFile(seedNavigationMigration + "." + direction + ".sql")
	if err != nil {
		t.Fatal(err)
	}
	before = readSeedNavigationCounts(t, db)
	// SET LOCAL in the up script requires a transaction.
	if err := db.Transaction(func(tx *gorm.DB) error { return tx.Exec(string(script)).Error }); err != nil {
		t.Fatalf("execute navigation %s SQL: %v", direction, err)
	}
	after = readSeedNavigationCounts(t, db)
	if before != after {
		t.Fatalf("navigation %s changed row counts: %+v -> %+v", direction, before, after)
	}
	return before, after
}
