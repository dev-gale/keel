package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	systemapi "keel/server/internal/modules/system/api"
	"keel/server/internal/modules/system/options"
	"keel/server/internal/modules/system/position"
	"keel/server/internal/modules/system/role"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/apperror"
)

func TestP2OptionsIntegration(t *testing.T) {
	f := setupX1(t, true)
	tenantID := f.tenant.ID
	t.Cleanup(func() {
		if err := f.db.Exec("DELETE FROM sys_positions WHERE tenant_id = ?", tenantID).Error; err != nil {
			t.Error(err)
		}
	})
	base := model.SoftAuditBase{AuditBase: model.AuditBase{TenantID: tenantID}}
	insert := func(row any) {
		t.Helper()
		if err := f.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	const size = 150
	roles := make([]model.Role, size)
	positions := make([]model.Position, size)
	apis := make([]model.API, size)
	label := func(n int) string { return fmt.Sprintf("Option %03d", n) }
	for i := range size {
		code, status := fmt.Sprintf("p2_option_%03d", i), "enabled"
		if i == 119 {
			status = "disabled"
		}
		roles[i] = model.Role{SoftAuditBase: base, Code: code, Name: label(i), Status: status, DataScope: "all"}
		positions[i] = model.Position{SoftAuditBase: base, Code: code, Name: label(i), Status: status}
		apis[i] = model.API{SoftAuditBase: base, Method: "GET", Path: "/api/v1/p2/" + code, Name: label(i), Status: status}
	}
	insert(&roles)
	insert(&positions)
	insert(&apis)
	// The login is a regular tenant user so Casbin must authorize each route.
	insert(&model.UserRole{TenantID: tenantID, UserID: f.user.ID, RoleID: roles[0].ID})
	menu := model.Menu{SoftAuditBase: base, Code: "p2_options", Name: "Options", Type: "menu", Status: "enabled"}
	insert(&menu)
	insert(&model.RoleMenu{TenantID: tenantID, RoleID: roles[0].ID, MenuID: menu.ID})

	protected := f.router.Group("/api/v1", auth.RequireAuth(f.auth), f.authz.Middleware())
	scope := datascope.NewResolver(f.db)
	roleRepo := role.NewGormRepository(f.db)
	role.NewHandler(role.NewService(roleRepo, roleRepo, nil, nil, nil), scope).RegisterRoutes(protected)
	position.NewHandler(position.NewService(position.NewGormRepository(f.db)), scope).RegisterRoutes(protected)
	apiRepo := systemapi.NewGormRepository(f.db)
	systemapi.NewHandler(systemapi.NewService(apiRepo, apiRepo, nil), scope).RegisterRoutes(protected)
	token := f.login(t, x1Password).AccessToken
	cases := []struct {
		path     string
		selected int64
		search   int64
		ids      []string
	}{
		{"/api/v1/roles/options", roles[119].ID, roles[120].ID, nil},
		{"/api/v1/positions/options", positions[119].ID, positions[120].ID, nil},
		{"/api/v1/apis/options", apis[119].ID, apis[120].ID, nil},
	}
	for i := range size {
		cases[0].ids = append(cases[0].ids, fmt.Sprint(roles[i].ID))
		cases[1].ids = append(cases[1].ids, fmt.Sprint(positions[i].ID))
		cases[2].ids = append(cases[2].ids, fmt.Sprint(apis[i].ID))
	}
	if err := f.authz.Reload(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		f.request(t, "GET", tc.path, "", "", nil, 401, apperror.CodeUnauthorized)
		f.request(t, "GET", tc.path, token, "", nil, 403, apperror.CodeForbidden)
		registered := model.API{SoftAuditBase: base, Method: "GET", Path: tc.path, Name: "Options", Status: "enabled"}
		insert(&registered)
		insert(&model.MenuAPI{TenantID: tenantID, MenuID: menu.ID, APIID: registered.ID})
	}
	if err := f.authz.Reload(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			get := func(params url.Values) []options.View {
				t.Helper()
				req := httptest.NewRequest(http.MethodGet, tc.path+"?"+params.Encode(), nil)
				req.Header.Set("Authorization", "Bearer "+token)
				w := httptest.NewRecorder()
				f.router.ServeHTTP(w, req)
				var envelope struct {
					Data []options.View
				}
				if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || w.Code != 200 || envelope.Data == nil {
					t.Fatalf("GET %s: %d %s (%v)", req.URL, w.Code, w.Body.String(), err)
				}
				return envelope.Data
			}
			rows := get(url.Values{"page": {"2"}, "page_size": {"150"}})
			if len(rows) != options.Limit {
				t.Fatalf("options count = %d, want %d", len(rows), options.Limit)
			}
			for _, row := range rows {
				if row.Status != "enabled" {
					t.Fatalf("default search returns non-enabled row %+v", row)
				}
			}
			rows = get(url.Values{"keyword": {"p2_OPTION_120"}})
			if len(rows) != 1 || rows[0] != (options.View{ID: tc.search, Label: label(120), Status: "enabled"}) {
				t.Fatalf("keyword results: %+v", rows)
			}
			if rows := get(url.Values{"keyword": {label(119)}}); len(rows) != 0 {
				t.Fatalf("disabled keyword results: %+v", rows)
			}
			id := fmt.Sprint(tc.selected)
			selected := options.View{ID: tc.selected, Label: label(119), Status: "disabled"}
			rows = get(url.Values{"ids": {id + "," + id}})
			if len(rows) != 1 || rows[0] != selected {
				t.Fatalf("selected results: %+v", rows)
			}
			if rows := get(url.Values{"ids": {strings.Join(tc.ids, ",")}}); len(rows) != options.Limit {
				t.Fatalf("IDs-only response has %d results, want %d", len(rows), options.Limit)
			}
			rows = get(url.Values{"keyword": {"Option"}, "ids": {id}})
			if len(rows) != options.Limit || rows[0] != selected {
				t.Fatalf("selected ID should precede capped keyword results: %+v", rows)
			}
			f.request(t, "GET", tc.path+"?ids=0,invalid", token, "", nil, 400, apperror.CodeInvalidArgument)
		})
	}
}
