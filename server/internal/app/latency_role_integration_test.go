package app

import (
	"context"
	"testing"

	"gorm.io/gorm"

	"keel/server/internal/modules/system/role"
	model "keel/server/internal/persistence"
	"keel/server/internal/shared/contextx"
)

func TestLatencyRolePageMemberCounts(t *testing.T) {
	f := setupX1(t, true)
	tenantID := f.tenant.ID
	roles := []model.Role{
		{TenantID: tenantID, Code: "latency_a", Name: "Alpha", Status: "enabled", DataScope: "self"},
		{TenantID: tenantID, Code: "latency_b", Name: "Bravo", Status: "enabled", DataScope: "self"},
		{TenantID: tenantID, Code: "latency_c", Name: "Charlie", Status: "enabled", DataScope: "self"},
	}
	if err := f.db.Create(&roles).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&model.UserRole{TenantID: tenantID, RoleID: roles[0].ID, UserID: f.user.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Delete(&roles[2]).Error; err != nil {
		t.Fatal(err)
	}
	ctx := contextx.WithPrincipal(t.Context(), contextx.Principal{TenantID: tenantID, UserID: f.user.ID})
	ctx = context.WithValue(ctx, latencyRoleQueryKey{}, true)
	queries := 0
	countQuery := func(tx *gorm.DB) {
		if tx.Statement.Context.Value(latencyRoleQueryKey{}) == true {
			queries++
		}
	}
	if err := f.db.Callback().Query().Before("gorm:query").Register("test:latency-role-query", countQuery); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Callback().Row().Before("gorm:row").Register("test:latency-role-row", countQuery); err != nil {
		t.Fatal(err)
	}
	repo := role.NewGormRepository(f.db)
	page, err := repo.List(ctx, role.RoleFilter{TenantID: tenantID, Page: 1, PageSize: 20})
	if err != nil || queries != 3 || page.Total != 2 || len(page.Items) != 2 ||
		page.Items[0].ID != roles[0].ID || page.Items[0].UserCount != 1 ||
		page.Items[1].ID != roles[1].ID || page.Items[1].UserCount != 0 {
		t.Fatalf("page=%+v queries=%d err=%v", page, queries, err)
	}
	queries = 0
	page, err = repo.List(ctx, role.RoleFilter{TenantID: tenantID, Page: 2, PageSize: 20})
	if err != nil || queries != 2 || page.Total != 2 || len(page.Items) != 0 {
		t.Fatalf("empty page=%+v queries=%d err=%v", page, queries, err)
	}
}

type latencyRoleQueryKey struct{}
