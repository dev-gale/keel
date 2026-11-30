package auth

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pquerna/otp/totp"

	model "keel/server/internal/persistence"
	"keel/server/internal/shared/apperror"
)

func securityTestRouter(service *Service) *gin.Engine {
	router := gin.New()
	h := NewHandler(service, service.Config(), nil, nil)
	auth := router.Group("/api/v1/auth")
	auth.POST("/login", h.Login)
	auth.POST("/mfa/enroll/setup", h.MFASetup)
	auth.POST("/mfa/enroll/confirm", h.MFAConfirm)
	auth.POST("/mfa/verify", h.MFAVerify)
	auth.POST("/mfa/recovery", h.MFARecovery)
	account := auth.Group("", RequireAuth(service))
	account.GET("/security", h.MFASecurity)
	account.POST("/account/mfa/setup", h.AccountMFASetup)
	account.POST("/account/mfa/confirm", h.AccountMFAConfirm)
	account.DELETE("/oidc/:provider/link", h.UnlinkIdentity)
	return router
}

func securityRequest(router http.Handler, method, path, access, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/auth"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if access != "" {
		req.Header.Set("Authorization", "Bearer "+access)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func securityResponse(t *testing.T, w *httptest.ResponseRecorder, wantStatus int, data any) json.RawMessage {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("status = %d, want %d: %s", w.Code, wantStatus, w.Body.String())
	}
	var envelope struct{ Data json.RawMessage }
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if data != nil {
		if err := json.Unmarshal(envelope.Data, data); err != nil {
			t.Fatal(err)
		}
	}
	return envelope.Data
}

func requireNoRecoveryCodes(t *testing.T, data json.RawMessage) {
	t.Helper()
	if strings.Contains(string(data), `"recovery_codes"`) {
		t.Fatal("unexpected recovery_codes field")
	}
}

func testMFAEnrollmentHTTP(t *testing.T, service *Service, user model.User) {
	t.Helper()
	router := securityTestRouter(service)
	loginBody := fmt.Sprintf(`{"username":%q,"password":"MfaUser@Test123"}`, user.Username)
	login := func(kind string) string {
		t.Helper()
		var result LoginResult
		data := securityResponse(t, securityRequest(router, http.MethodPost, "/login", "", loginBody), http.StatusOK, &result)
		requireNoRecoveryCodes(t, data)
		if !result.MFARequired || result.MFAChallengeType != kind || result.MFAChallengeToken == "" || result.AccessToken != "" {
			t.Fatalf("expected a pending %s challenge", kind)
		}
		return result.MFAChallengeToken
	}
	enrollToken := login(MFAChallengeEnroll)
	staleToken := login(MFAChallengeEnroll)
	setupBody := fmt.Sprintf(`{"challenge_token":%q}`, enrollToken)
	var setup MFASetup
	securityResponse(t, securityRequest(router, http.MethodPost, "/mfa/enroll/setup", "", setupBody), http.StatusOK, &setup)
	if setup.Secret == "" || !strings.HasPrefix(setup.OTPAuthURL, "otpauth://totp/") {
		t.Fatal("expected TOTP setup payload")
	}
	code, err := totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	confirmBody := fmt.Sprintf(`{"challenge_token":%q,"code":%q}`, enrollToken, code)
	securityResponse(t, securityRequest(router, http.MethodPost, "/mfa/verify", "", confirmBody), http.StatusConflict, nil)
	securityResponse(t, securityRequest(router, http.MethodPost, "/mfa/recovery", "", setupBody), http.StatusConflict, nil)
	var confirmed LoginResult
	w := securityRequest(router, http.MethodPost, "/mfa/enroll/confirm", "", confirmBody)
	securityResponse(t, w, http.StatusOK, &confirmed)
	if confirmed.AccessToken == "" || confirmed.Profile.User.ID != user.ID || len(confirmed.RecoveryCodes) != service.Config().MFA.RecoveryCodes {
		t.Fatal("expected a session and the configured number of recovery codes")
	}
	var refreshCookie *http.Cookie
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == service.Config().CookieName {
			refreshCookie = cookie
		}
	}
	if refreshCookie == nil || refreshCookie.Value == "" || !refreshCookie.HttpOnly || strings.Contains(w.Body.String(), refreshCookie.Value) {
		t.Fatal("expected refresh token exclusively in an HttpOnly cookie")
	}
	securityResponse(t, securityRequest(router, http.MethodGet, "/security", confirmed.AccessToken, ""), http.StatusOK, nil)
	requireNoRecoveryCodes(t, securityResponse(t, securityRequest(router, http.MethodPost, "/mfa/enroll/confirm", "", confirmBody), http.StatusUnauthorized, nil))
	staleBody := fmt.Sprintf(`{"challenge_token":%q}`, staleToken)
	securityResponse(t, securityRequest(router, http.MethodPost, "/mfa/enroll/setup", "", staleBody), http.StatusUnauthorized, nil)

	verifyToken := login(MFAChallengeVerify)
	code, err = totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	verifyBody := fmt.Sprintf(`{"challenge_token":%q,"code":%q}`, verifyToken, code)
	securityResponse(t, securityRequest(router, http.MethodPost, "/mfa/enroll/setup", "", verifyBody), http.StatusConflict, nil)
	securityResponse(t, securityRequest(router, http.MethodPost, "/mfa/enroll/confirm", "", verifyBody), http.StatusConflict, nil)
	var verified LoginResult
	requireNoRecoveryCodes(t, securityResponse(t, securityRequest(router, http.MethodPost, "/mfa/verify", "", verifyBody), http.StatusOK, &verified))
	if verified.AccessToken == "" {
		t.Fatal("expected a session after TOTP verification")
	}
}

func TestX4AccountMFAConfirmHTTP(t *testing.T) {
	service, db, _ := newMFAIntegrationService(t)
	user := createMFAUser(t, db, "account_confirm")
	router := securityTestRouter(service)
	login := func() *LoginResult {
		t.Helper()
		result, err := service.Login(t.Context(), user.Username, "MfaUser@Test123", "", "", "127.0.0.1", "mfa-test", "")
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	first, other := login(), login()
	var setup MFASetup
	securityResponse(t, securityRequest(router, http.MethodPost, "/account/mfa/setup", first.AccessToken, ""), http.StatusOK, &setup)
	code, err := totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var confirmed struct {
		RecoveryCodes   []string `json:"recovery_codes"`
		ReLoginRequired bool     `json:"re_login_required"`
	}
	body := fmt.Sprintf(`{"code":%q}`, code)
	securityResponse(t, securityRequest(router, http.MethodPost, "/account/mfa/confirm", first.AccessToken, body), http.StatusOK, &confirmed)
	if len(confirmed.RecoveryCodes) != service.Config().MFA.RecoveryCodes || !confirmed.ReLoginRequired {
		t.Fatal("expected recovery codes and a new sign-in requirement")
	}
	for _, session := range []*LoginResult{first, other} {
		securityResponse(t, securityRequest(router, http.MethodGet, "/security", session.AccessToken, ""), http.StatusUnauthorized, nil)
	}
	challenge := login()
	verified, err := service.VerifyMFA(t.Context(), challenge.MFAChallengeToken, code, "127.0.0.1", "mfa-test")
	if err != nil {
		t.Fatal(err)
	}
	var info SecurityInfo
	requireNoRecoveryCodes(t, securityResponse(t, securityRequest(router, http.MethodGet, "/security", verified.AccessToken, ""), http.StatusOK, &info))
	if !info.MFAEnabled || info.RecoveryCodesRemaining != int64(len(confirmed.RecoveryCodes)) {
		t.Fatalf("unexpected security state: %+v", info)
	}
	requireNoRecoveryCodes(t, securityResponse(t, securityRequest(router, http.MethodPost, "/account/mfa/confirm", verified.AccessToken, body), http.StatusConflict, nil))
}

func TestX4OIDCUnlinkHTTP(t *testing.T) {
	service, db, _ := newMFAIntegrationService(t)
	router := securityTestRouter(service)
	for _, test := range []struct {
		name        string
		hasPassword bool
		providers   []string
		wantOK      int
		wantLeft    int64
	}{
		{name: "sso_only", providers: []string{"first"}, wantLeft: 1},
		{name: "with_password", hasPassword: true, providers: []string{"first"}, wantOK: 1},
		{name: "concurrent_sso", providers: []string{"first", "second"}, wantOK: 1, wantLeft: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			user := createMFAUser(t, db, test.name)
			if !test.hasPassword {
				user.PasswordHash = ""
				if err := db.Model(&user).Update("password_hash", "").Error; err != nil {
					t.Fatal(err)
				}
			}
			for _, provider := range test.providers {
				identity := model.AuthIdentity{TenantID: user.TenantID, UserID: user.ID, Provider: provider, Subject: user.Username}
				if err := db.Create(&identity).Error; err != nil {
					t.Fatal(err)
				}
			}
			login, err := service.CompleteAuthentication(t.Context(), user, "127.0.0.1", "oidc-test", "", "oidc:first")
			if err != nil {
				t.Fatal(err)
			}
			unlink := func(provider string) *httptest.ResponseRecorder {
				return securityRequest(router, http.MethodDelete, "/oidc/"+provider+"/link", login.AccessToken, "")
			}
			securityResponse(t, unlink("missing"), http.StatusNotFound, nil)
			responses := make(chan *httptest.ResponseRecorder, len(test.providers))
			for _, provider := range test.providers {
				go func() { responses <- unlink(provider) }()
			}
			var ok int
			for range test.providers {
				w := <-responses
				if w.Code == http.StatusOK {
					ok++
					continue
				}
				securityResponse(t, w, http.StatusConflict, nil)
				var result struct {
					Code    int
					Message string
				}
				if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Code != apperror.CodeLastLoginMethod || result.Message != "last_login_method" {
					t.Fatalf("expected last_login_method: %s (%v)", w.Body.String(), err)
				}
			}
			var remaining int64
			if err := db.Model(&model.AuthIdentity{}).Where("user_id = ?", user.ID).Count(&remaining).Error; err != nil {
				t.Fatal(err)
			}
			if ok != test.wantOK || remaining != test.wantLeft {
				t.Fatalf("unlinks = %d, remaining identities = %d; want %d and %d", ok, remaining, test.wantOK, test.wantLeft)
			}
		})
	}
}
