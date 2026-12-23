package auth

import (
	"testing"
	"time"

	"gorm.io/gorm"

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

func TestBuildMenuTreeKeepsNestedDirectoriesInAnyRowOrder(t *testing.T) {
	level1, level2, level3 := int64(1), int64(2), int64(3)
	menus := []model.Menu{
		{Base: model.Base{ID: 4}, ParentID: &level3, Type: "menu", Name: "leaf", Visible: true, Sort: 1},
		{Base: model.Base{ID: 2}, ParentID: &level1, Type: "directory", Name: "level-2", Visible: true, Sort: 1},
		{Base: model.Base{ID: 3}, ParentID: &level2, Type: "directory", Name: "level-3", Visible: true, Sort: 1},
		{Base: model.Base{ID: 1}, Type: "directory", Name: "level-1", Visible: true, Sort: 1},
	}
	tree := buildMenuTree(menus)
	if len(tree) != 1 || tree[0].Name != "level-1" || len(tree[0].Children) != 1 {
		t.Fatalf("unexpected first two levels: %#v", tree)
	}
	second := tree[0].Children[0]
	if second.Name != "level-2" || len(second.Children) != 1 || second.Children[0].Name != "level-3" {
		t.Fatalf("unexpected third level: %#v", second)
	}
	leaf := second.Children[0].Children
	if len(leaf) != 1 || leaf[0].Name != "leaf" || leaf[0].Type != "menu" {
		t.Fatalf("unexpected fourth level: %#v", leaf)
	}
}

func TestBuildMenuTreeDropsNodesWithoutParent(t *testing.T) {
	missing := int64(99)
	menus := []model.Menu{
		{Base: model.Base{ID: 2}, ParentID: &missing, Type: "menu", Name: "orphan", Visible: true},
	}
	if tree := buildMenuTree(menus); len(tree) != 0 {
		t.Fatalf("orphans must not be promoted: %#v", tree)
	}
}

func TestProfileSeparatesButtonPermissionsFromNavigation(t *testing.T) {
	user := model.User{Username: "viewer", Status: "enabled"}
	menus := []model.Menu{
		{Base: model.Base{ID: 1}, Code: "system_user", Type: "menu", Name: "users", Visible: true},
		{Base: model.Base{ID: 2}, Code: "system_user_edit", Type: "button", Visible: true, PermCode: "user:edit"},
	}
	profile := profileFrom(user, []string{"viewer"}, menus)
	if len(profile.Menus) != 1 || profile.Menus[0].Code != "system_user" {
		t.Fatalf("unexpected navigation: %#v", profile.Menus)
	}
	if len(profile.Permissions) != 1 || profile.Permissions[0] != "user:edit" {
		t.Fatalf("unexpected permissions: %#v", profile.Permissions)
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
