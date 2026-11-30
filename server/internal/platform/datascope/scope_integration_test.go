package datascope

import (
	"context"
	"fmt"
	"os"
	"sort"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/shared/contextx"
)

func TestResolverScopes(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	makeOrg := func(name string, parent *int64) model.Org {
		org := model.Org{TenantID: 1, ParentID: parent, Name: name, Code: "scope_" + suffix + "_" + name, Status: "enabled"}
		if err := db.Create(&org).Error; err != nil {
			t.Fatal(err)
		}
		return org
	}
	orgA := makeOrg("a", nil)
	orgAChild := makeOrg("a-child", &orgA.ID)
	orgB := makeOrg("b", nil)
	user := model.User{TenantID: 1, OrgID: &orgA.ID, Username: "scope_user_" + suffix, PasswordHash: "x", Status: "enabled"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Where("user_id = ?", user.ID).Delete(&model.UserRole{}).Error
		_ = db.Where("code LIKE ?", "scope_role_"+suffix+"%").Delete(&model.Role{}).Error
		_ = db.Unscoped().Delete(&model.User{}, user.ID).Error
		_ = db.Unscoped().Delete(&model.Org{}, []int64{orgA.ID, orgAChild.ID, orgB.ID}).Error
	})
	makeRole := func(name, scope string) model.Role {
		role := model.Role{TenantID: 1, Code: "scope_role_" + suffix + "_" + name, Name: name, DataScope: scope, Status: "enabled"}
		if err := db.Create(&role).Error; err != nil {
			t.Fatal(err)
		}
		return role
	}
	assign := func(roles ...model.Role) {
		_ = db.Where("user_id = ?", user.ID).Delete(&model.UserRole{}).Error
		for _, role := range roles {
			if err := db.Create(&model.UserRole{TenantID: 1, UserID: user.ID, RoleID: role.ID}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	resolver := NewResolver(db)
	principal := contextx.Principal{UserID: user.ID, TenantID: 1}
	resolve := func() Scope {
		scope, err := resolver.Resolve(context.Background(), principal)
		if err != nil {
			t.Fatal(err)
		}
		sort.Slice(scope.OrgIDs, func(i, j int) bool { return scope.OrgIDs[i] < scope.OrgIDs[j] })
		return scope
	}

	t.Run("org", func(t *testing.T) {
		assign(makeRole("org", "org"))
		scope := resolve()
		if scope.All || scope.Self || len(scope.OrgIDs) != 1 || scope.OrgIDs[0] != orgA.ID {
			t.Fatalf("unexpected org scope: %#v", scope)
		}
	})
	t.Run("org children", func(t *testing.T) {
		assign(makeRole("children", "org_children"))
		scope := resolve()
		if len(scope.OrgIDs) != 2 || scope.OrgIDs[0] != orgA.ID || scope.OrgIDs[1] != orgAChild.ID {
			t.Fatalf("unexpected org children scope: %#v", scope)
		}
	})
	t.Run("custom org", func(t *testing.T) {
		role := makeRole("custom", "custom_org")
		if err := db.Create(&model.RoleOrg{TenantID: 1, RoleID: role.ID, OrgID: orgB.ID}).Error; err != nil {
			t.Fatal(err)
		}
		assign(role)
		scope := resolve()
		if len(scope.OrgIDs) != 1 || scope.OrgIDs[0] != orgB.ID {
			t.Fatalf("unexpected custom org scope: %#v", scope)
		}
	})
	t.Run("self", func(t *testing.T) {
		assign(makeRole("self", "self"))
		scope := resolve()
		if !scope.Self || len(scope.OrgIDs) != 0 || scope.UserID != user.ID {
			t.Fatalf("unexpected self scope: %#v", scope)
		}
	})
	t.Run("multiple roles union", func(t *testing.T) {
		assign(makeRole("union_one", "org"), makeRole("union_two", "self"))
		scope := resolve()
		if !scope.Self || len(scope.OrgIDs) != 1 || scope.OrgIDs[0] != orgA.ID {
			t.Fatalf("unexpected union scope: %#v", scope)
		}
	})
	t.Run("all", func(t *testing.T) {
		assign(makeRole("all", "all"))
		scope := resolve()
		if !scope.All {
			t.Fatalf("unexpected all scope: %#v", scope)
		}
	})
	t.Run("super bypass", func(t *testing.T) {
		scope, err := resolver.Resolve(context.Background(), contextx.Principal{UserID: user.ID, TenantID: 1, IsSuper: true})
		if err != nil {
			t.Fatal(err)
		}
		if !scope.All {
			t.Fatalf("super admin should bypass data scope: %#v", scope)
		}
	})
}
