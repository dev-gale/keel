package options

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lib/pq"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	model "keel/server/internal/persistence"
)

func TestOptionsQuerySQL(t *testing.T) {
	db, err := gorm.Open(postgres.Open("host=localhost user=unused dbname=unused"), &gorm.Config{
		DryRun: true, DisableAutomaticPing: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })

	var statement string
	var vars []any
	if err := db.Callback().Query().After("gorm:query").Register("capture_options", func(tx *gorm.DB) {
		statement = tx.Statement.SQL.String()
		vars = tx.Statement.Vars
	}); err != nil {
		t.Fatal(err)
	}

	q := Query{Keyword: ` a_% `, CSV: "37, 37, 120"}
	if err := q.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := List(db.Model(&model.Role{}), 42, q, []string{"code", "name"}, "id ASC"); err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		`SELECT id, name AS label, status FROM "sys_roles"`,
		`tenant_id = $1 AND (id = ANY($2::bigint[]) OR (status = $3 AND (code ILIKE $4 OR name ILIKE $5)))`,
		`"sys_roles"."deleted_at" IS NULL`,
		`ORDER BY CASE WHEN id = ANY($6::bigint[]) THEN 0 ELSE 1 END, id ASC LIMIT $7`,
	} {
		if !strings.Contains(statement, fragment) {
			t.Fatalf("SQL missing %q in %s", fragment, statement)
		}
	}
	ids := pq.Int64Array{37, 120}
	want := []any{int64(42), ids, "enabled", `%a\_\%%`, `%a\_\%%`, ids, Limit}
	if !reflect.DeepEqual(vars, want) {
		t.Fatalf("SQL args = %#v, want %#v", vars, want)
	}
}
