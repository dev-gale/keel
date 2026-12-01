package app

import (
	"fmt"
	"log/slog"
	"net/http"
	"testing"

	"keel/server/internal/modules/system/user"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/apperror"
)

// Cross-organization access is still denied after tenancy was removed: the
// organization data scope must keep blocking reads and writes outside it, and
// must fail closed when the user ends up with no scope at all.
func TestScopedUserAccessAcrossOrganizations(t *testing.T) {
	f := setupX1(t)
	create := func(row any) {
		t.Helper()
		if err := f.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	home := model.Org{Code: "scope_home", Name: "Home"}
	other := model.Org{Code: "scope_other", Name: "Other"}
	create(&home)
	create(&other)
	if err := f.db.Model(&model.User{}).Where("id = ?", f.user.ID).Update("org_id", home.ID).Error; err != nil {
		t.Fatal(err)
	}
	operator := model.Role{Code: "scoped_operator", Name: "Scoped operator", DataScope: "org", Status: "enabled"}
	create(&operator)
	create(&model.UserRole{UserID: f.user.ID, RoleID: operator.ID})
	target := model.User{OrgID: &other.ID, Username: "other_org_user", PasswordHash: "unused", Nickname: "Unchanged"}
	create(&target)

	login := f.login(t, x1Password)
	group := f.router.Group("/api/v1", auth.RequireAuth(f.auth))
	repo := user.NewGormRepository(f.db)
	user.NewHandler(user.NewService(repo, repo, nil, nil, nil, nil, slog.Default()), datascope.NewResolver(f.db)).RegisterRoutes(group)
	ownPath := fmt.Sprintf("/api/v1/users/%d", f.user.ID)
	otherPath := fmt.Sprintf("/api/v1/users/%d", target.ID)

	f.request(t, http.MethodGet, ownPath, login.AccessToken, "", nil, http.StatusOK, apperror.CodeOK)
	f.request(t, http.MethodPut, ownPath, login.AccessToken, `{"nickname":"Renamed inside scope"}`, nil, http.StatusOK, apperror.CodeOK)
	f.request(t, http.MethodGet, otherPath, login.AccessToken, "", nil, http.StatusNotFound, apperror.CodeNotFound)
	f.request(t, http.MethodPut, otherPath, login.AccessToken, `{"nickname":"Denied"}`, nil, http.StatusNotFound, apperror.CodeNotFound)
	f.request(t, http.MethodPut, ownPath, login.AccessToken, fmt.Sprintf(`{"org_id":%d}`, other.ID), nil, http.StatusForbidden, apperror.CodeForbidden)

	if err := f.db.Where("user_id = ? AND role_id = ?", f.user.ID, operator.ID).Delete(&model.UserRole{}).Error; err != nil {
		t.Fatal(err)
	}
	f.request(t, http.MethodGet, ownPath, login.AccessToken, "", nil, http.StatusNotFound, apperror.CodeNotFound)
	f.request(t, http.MethodPut, ownPath, login.AccessToken, `{"nickname":"Denied"}`, nil, http.StatusNotFound, apperror.CodeNotFound)

	var stored model.User
	if err := f.db.First(&stored, target.ID).Error; err != nil || stored.Nickname != "Unchanged" {
		t.Fatalf("out-of-scope user changed: %+v (%v)", stored, err)
	}
}
