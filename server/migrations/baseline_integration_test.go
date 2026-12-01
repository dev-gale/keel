package migrations

import (
	"context"
	"crypto/rand"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/lib/pq"
)

func TestSingleInstanceBaseline(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_DSN to a test PostgreSQL URL with CREATEDB")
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
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	name := "keel_baseline_test_" + strings.ToLower(rand.Text())
	ident := pq.QuoteIdentifier(name)
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+ident+" TEMPLATE template0"); err != nil {
		t.Fatalf("create disposable baseline database: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(ctx, "DROP DATABASE "+ident); err != nil {
			t.Errorf("drop disposable baseline database: %v", err)
		}
	})

	baselineDSN := forDatabase(name)
	source, err := iofs.New(FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	migrator, err := migrate.NewWithSourceInstance("iofs", source, baselineDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sourceErr, dbErr := migrator.Close(); sourceErr != nil || dbErr != nil {
			t.Errorf("close migrator: source=%v db=%v", sourceErr, dbErr)
		}
	})
	if err := migrator.Migrate(16); err != nil {
		t.Fatal(err)
	}
	if version, dirty, err := migrator.Version(); err != nil || version != 16 || dirty {
		t.Fatalf("baseline version = %d, dirty = %t, err = %v", version, dirty, err)
	}

	db, err := sql.Open("postgres", baselineDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	checks := []struct {
		name  string
		query string
		want  int
	}{
		{"APIs", "SELECT count(*) FROM sys_apis", 67},
		{"menus", "SELECT count(*) FROM sys_menus", 51},
		{"menu API links", "SELECT count(*) FROM sys_menu_apis", 71},
		{"removed routes", "SELECT count(*) FROM sys_apis WHERE path ~ '(^|/)(tenants|tenant-packages|switch-tenant)(/|$)'", 0},
		{"removed columns", "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'public' AND (column_name LIKE 'tenant%' OR column_name = 'platform_session')", 0},
		{"removed tables", "SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name IN ('sys_tenants', 'sys_tenant_packages')", 0},
		{"row security", "SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND (c.relrowsecurity OR c.relforcerowsecurity)", 0},
		{"anonymous audit rows", "SELECT count(*) FROM sys_logs WHERE user_id = 0", 0},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			var got int
			if err := db.QueryRowContext(t.Context(), check.query).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != check.want {
				t.Errorf("got %d, want %d", got, check.want)
			}
		})
	}
}
