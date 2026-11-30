package auth

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"keel/server/internal/config"
	model "keel/server/internal/persistence"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("Strong@Password123")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword("Strong@Password123", hash) {
		t.Fatal("expected password to verify")
	}
	if VerifyPassword("Wrong@Password123", hash) {
		t.Fatal("wrong password must not verify")
	}
}

func TestValidatePassword(t *testing.T) {
	if err := ValidatePassword("short", 12); err == nil {
		t.Fatal("expected short password rejection")
	}
	if err := ValidatePassword("alllowercase123!", 12); err == nil {
		t.Fatal("expected missing uppercase rejection")
	}
	if err := ValidatePassword("Strong@Password123", 12); err != nil {
		t.Fatalf("expected strong password acceptance: %v", err)
	}
}

func TestTokenHashIsStableAndSecretBound(t *testing.T) {
	first := NewTokenManager("01234567890123456789012345678901")
	second := NewTokenManager("another-secret-012345678901234567")
	raw, err := first.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if first.Hash(raw) != first.Hash(raw) {
		t.Fatal("token hashes should be stable")
	}
	if first.Hash(raw) == second.Hash(raw) {
		t.Fatal("token hashes must be bound to the server secret")
	}
	if raw == first.Hash(raw) {
		t.Fatal("stored hash must differ from token")
	}
}

func TestBuildMenuTreeNestsChildren(t *testing.T) {
	parentID := int64(1)
	menus := []model.Menu{
		{Base: model.Base{ID: 1, CreatedAt: time.Now()}, Type: "directory", Name: "system", Visible: true},
		{Base: model.Base{ID: 2, CreatedAt: time.Now()}, ParentID: &parentID, Type: "menu", Name: "users", Visible: true, Sort: 2},
		{Base: model.Base{ID: 3, CreatedAt: time.Now()}, ParentID: &parentID, Type: "menu", Name: "roles", Visible: true, Sort: 1},
	}
	tree := buildMenuTree(menus)
	if len(tree) != 1 {
		t.Fatalf("expected one root, got %d", len(tree))
	}
	if len(tree[0].Children) != 2 {
		t.Fatalf("expected two children, got %d", len(tree[0].Children))
	}
	if tree[0].Children[0].Name != "roles" {
		t.Fatalf("children should be sorted by sort field, got %q", tree[0].Children[0].Name)
	}
}

func TestProfileFiltersTenantMenusWhenDisabled(t *testing.T) {
	user := model.User{TenantID: 1, Username: "viewer", Status: "enabled"}
	menus := []model.Menu{
		{Base: model.Base{ID: 1}, Code: "system_tenant", Type: "menu", Name: "tenant", Visible: true, PermCode: "tenant:view"},
		{Base: model.Base{ID: 2}, Code: "system_user", Type: "menu", Name: "users", Visible: true, PermCode: "user:view"},
	}
	profile := profileFrom(user, []string{"viewer"}, menus, config.Features{TenantEnabled: false})
	if len(profile.Menus) != 1 || profile.Menus[0].Code != "system_user" {
		t.Fatalf("tenant menus should be filtered: %#v", profile.Menus)
	}
	if len(profile.Permissions) != 1 || profile.Permissions[0] != "user:view" {
		t.Fatalf("tenant permissions should be filtered: %#v", profile.Permissions)
	}
}

func TestSameOrigin(t *testing.T) {
	allowed := []string{"https://admin.example.com"}
	if !sameOrigin("https://admin.example.com", allowed) {
		t.Fatal("expected configured origin")
	}
	if sameOrigin("https://evil.example.com", allowed) {
		t.Fatal("unexpected origin must be rejected")
	}
}

var _ = gorm.ErrRecordNotFound
