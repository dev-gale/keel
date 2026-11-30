package auth

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"keel/server/internal/config"
	"keel/server/internal/platform/auth/oidc"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
	"keel/server/internal/shared/response"
)

// Handler is the HTTP surface of the auth facade.
type Handler struct {
	service *Service
	cfg     config.AuthConfig
	origins []string
	oidc    *OIDCService
}

func NewHandler(service *Service, cfg config.AuthConfig, origins []string, oidcService *OIDCService) *Handler {
	return &Handler{service: service, cfg: cfg, origins: origins, oidc: oidcService}
}

type loginRequest struct {
	Username    string `json:"username"`
	Password    string `json:"password"`
	CaptchaID   string `json:"captcha_id"`
	CaptchaCode string `json:"captcha_code"`
	DeviceName  string `json:"device_name"`
	TenantCode  string `json:"tenant_code"`
}

// validate rejects blank credentials before the service is invoked.
func (r loginRequest) validate() error {
	if strings.TrimSpace(r.Username) == "" || r.Password == "" {
		return errors.New("username and password are required")
	}
	return nil
}

func (h *Handler) Login(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.validate() != nil {
		response.Fail(c, apperror.Invalid("invalid login request"))
		return
	}
	result, err := h.service.LoginWithTenant(c.Request.Context(), req.TenantCode, req.Username, req.Password, req.CaptchaID, req.CaptchaCode, c.ClientIP(), c.Request.UserAgent(), req.DeviceName)
	if err != nil {
		switch {
		case errors.Is(err, ErrLoginRateLimited):
			response.Fail(c, apperror.New(apperror.CodeTooManyRequests, http.StatusTooManyRequests, "too many login attempts"))
		case errors.Is(err, ErrCaptchaInvalid):
			response.Fail(c, apperror.Invalid("captcha is invalid or expired"))
		case errors.Is(err, ErrSessionRevoked):
			response.Fail(c, apperror.New(apperror.CodeSessionRevoked, http.StatusUnauthorized, "session_revoked"))
		case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrAccountDisabled):
			response.Fail(c, apperror.New(apperror.CodeLoginFailed, http.StatusUnauthorized, "invalid username or password"))
		default:
			response.Fail(c, apperror.Internal(err))
		}
		return
	}
	if result.MFARequired {
		h.clearRefreshCookie(c)
		h.setMFAChallengeCookie(c, result.MFAChallengeToken)
		response.OK(c, result)
		return
	}
	h.clearMFAChallengeCookie(c)
	h.setRefreshCookie(c, result.RefreshToken, time.Now().Add(h.cfg.RefreshTTL.Duration))
	response.OK(c, result)
}

func (h *Handler) Refresh(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !h.originAllowed(c) {
		response.Fail(c, apperror.Forbidden("origin is not allowed"))
		return
	}
	raw, err := c.Cookie(h.cfg.CookieName)
	if err != nil || raw == "" {
		response.Fail(c, apperror.New(apperror.CodeTokenInvalid, http.StatusUnauthorized, "refresh token is missing or invalid"))
		return
	}
	result, err := h.service.Refresh(c.Request.Context(), raw, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		h.clearRefreshCookie(c)
		switch {
		case errors.Is(err, ErrSessionRevoked):
			response.Fail(c, apperror.New(apperror.CodeSessionRevoked, http.StatusUnauthorized, "session_revoked"))
		case errors.Is(err, ErrRefreshInvalid), errors.Is(err, ErrRefreshReplay), errors.Is(err, ErrAccountDisabled):
			response.Fail(c, apperror.New(apperror.CodeTokenInvalid, http.StatusUnauthorized, "refresh token is missing or invalid"))
		default:
			response.Fail(c, apperror.Internal(err))
		}
		return
	}
	h.setRefreshCookie(c, result.RefreshToken, time.Now().Add(h.cfg.RefreshTTL.Duration))
	response.OK(c, result)
}

func (h *Handler) Logout(c *gin.Context) {
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	if err := h.service.Logout(c.Request.Context(), principal.SessionID, "logout"); err != nil {
		response.Fail(c, apperror.Internal(err))
		return
	}
	h.clearRefreshCookie(c)
	response.OKNoData(c)
}

func (h *Handler) Me(c *gin.Context) {
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	profile, err := h.service.Profile(c.Request.Context(), principal.UserID, principal.TenantID, principal.PlatformSession)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, profile)
}

func (h *Handler) Sessions(c *gin.Context) {
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	sessions, err := h.service.Sessions(c.Request.Context(), principal.UserID, principal.SessionID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, sessions)
}

func (h *Handler) RevokeSession(c *gin.Context) {
	sessionID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || sessionID < 1 {
		response.Fail(c, apperror.Invalid("invalid session id"))
		return
	}
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	if err := h.service.RevokeSession(c.Request.Context(), principal.UserID, sessionID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) Captcha(c *gin.Context) {
	captchaView, err := h.service.NewCaptcha(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, captchaView)
}

type passwordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

// validate rejects requests missing either password field.
func (r passwordRequest) validate() error {
	if r.OldPassword == "" || r.NewPassword == "" {
		return errors.New("both passwords are required")
	}
	return nil
}

func (h *Handler) ChangePassword(c *gin.Context) {
	var req passwordRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.validate() != nil {
		response.Fail(c, apperror.Invalid("invalid password request"))
		return
	}
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	if err := h.service.ChangePassword(c.Request.Context(), principal.UserID, req.OldPassword, req.NewPassword); err != nil {
		response.Fail(c, err)
		return
	}
	h.clearRefreshCookie(c)
	response.OKNoData(c)
}

func (h *Handler) setRefreshCookie(c *gin.Context, value string, expires time.Time) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: h.cfg.CookieName, Value: value, Path: "/api/v1/auth", Expires: expires,
		MaxAge: int(time.Until(expires).Seconds()), HttpOnly: true, Secure: h.cfg.CookieSecure,
		SameSite: h.sameSiteMode(),
	})
}

func (h *Handler) setMFAChallengeCookie(c *gin.Context, value string) {
	expires := time.Now().Add(h.cfg.MFA.ChallengeTTL.Duration)
	http.SetCookie(c.Writer, &http.Cookie{
		Name: "keel_mfa", Value: value, Path: "/api/v1/auth", Expires: expires,
		MaxAge: int(time.Until(expires).Seconds()), HttpOnly: true, Secure: h.cfg.CookieSecure,
		SameSite: h.sameSiteMode(),
	})
}

func (h *Handler) clearMFAChallengeCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: "keel_mfa", Value: "", Path: "/api/v1/auth", MaxAge: -1,
		HttpOnly: true, Secure: h.cfg.CookieSecure, SameSite: h.sameSiteMode(),
	})
}

func (h *Handler) sameSiteMode() http.SameSite {
	switch strings.ToLower(h.cfg.CookieSameSite) {
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteLaxMode
	}
}

func (h *Handler) clearRefreshCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: h.cfg.CookieName, Value: "", Path: "/api/v1/auth", MaxAge: -1,
		HttpOnly: true, Secure: h.cfg.CookieSecure, SameSite: h.sameSiteMode(),
	})
}

func (h *Handler) originAllowed(c *gin.Context) bool {
	origin := c.GetHeader("Origin")
	if origin == "" || sameOrigin(origin, h.origins) {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == c.Request.Host
}

type mfaCodeRequest struct {
	ChallengeToken string `json:"challenge_token"`
	Code           string `json:"code"`
	RecoveryCode   string `json:"recovery_code"`
}

type mfaEnrollSetupRequest struct {
	ChallengeToken string `json:"challenge_token"`
}

func (r mfaEnrollSetupRequest) Validate() error {
	if strings.TrimSpace(r.ChallengeToken) == "" {
		return ErrMFAChallengeInvalid
	}
	return nil
}

type mfaConfirmRequest struct {
	ChallengeToken string `json:"challenge_token"`
	Code           string `json:"code"`
}

func (r mfaConfirmRequest) Validate() error {
	if strings.TrimSpace(r.Code) == "" {
		return apperror.Invalid("invalid MFA confirmation request")
	}
	return nil
}

func (h *Handler) MFAChallengeInfo(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	raw, _ := c.Cookie("keel_mfa")
	info, err := h.service.MFAChallengeInfo(c.Request.Context(), raw)
	if err != nil {
		response.Fail(c, apperror.New(apperror.CodeTokenInvalid, http.StatusUnauthorized, "MFA challenge is invalid or expired"))
		return
	}
	response.OK(c, info)
}

func (h *Handler) MFASetup(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !h.originAllowed(c) {
		response.Fail(c, apperror.Forbidden("origin is not allowed"))
		return
	}
	var req mfaEnrollSetupRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		response.Fail(c, apperror.Invalid("invalid MFA setup request"))
		return
	}
	if req.ChallengeToken == "" {
		req.ChallengeToken, _ = c.Cookie("keel_mfa")
	}
	if err := req.Validate(); err != nil {
		h.mfaError(c, err)
		return
	}
	setup, err := h.service.SetupMFAEnrollment(c.Request.Context(), req.ChallengeToken)
	if err != nil {
		h.mfaError(c, err)
		return
	}
	response.OK(c, setup)
}

func (h *Handler) MFAConfirm(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !h.originAllowed(c) {
		response.Fail(c, apperror.Forbidden("origin is not allowed"))
		return
	}
	var req mfaConfirmRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Validate() != nil {
		response.Fail(c, apperror.Invalid("invalid MFA confirmation request"))
		return
	}
	raw := req.ChallengeToken
	if raw == "" {
		raw, _ = c.Cookie("keel_mfa")
	}
	result, err := h.service.ConfirmMFAEnrollment(c.Request.Context(), raw, req.Code, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		h.mfaError(c, err)
		return
	}
	h.clearMFAChallengeCookie(c)
	h.setRefreshCookie(c, result.RefreshToken, time.Now().Add(h.cfg.RefreshTTL.Duration))
	response.OK(c, result)
}

func (h *Handler) MFAVerify(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !h.originAllowed(c) {
		response.Fail(c, apperror.Forbidden("origin is not allowed"))
		return
	}
	var req mfaCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperror.Invalid("invalid MFA request"))
		return
	}
	raw := req.ChallengeToken
	if raw == "" {
		raw, _ = c.Cookie("keel_mfa")
	}
	result, err := h.service.VerifyMFA(c.Request.Context(), raw, req.Code, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		h.mfaError(c, err)
		return
	}
	h.clearMFAChallengeCookie(c)
	h.setRefreshCookie(c, result.RefreshToken, time.Now().Add(h.cfg.RefreshTTL.Duration))
	response.OK(c, result)
}

func (h *Handler) MFARecovery(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !h.originAllowed(c) {
		response.Fail(c, apperror.Forbidden("origin is not allowed"))
		return
	}
	var req mfaCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Fail(c, apperror.Invalid("invalid MFA recovery request"))
		return
	}
	raw := req.ChallengeToken
	if raw == "" {
		raw, _ = c.Cookie("keel_mfa")
	}
	result, err := h.service.VerifyMFARecovery(c.Request.Context(), raw, req.RecoveryCode, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		h.mfaError(c, err)
		return
	}
	h.clearMFAChallengeCookie(c)
	h.setRefreshCookie(c, result.RefreshToken, time.Now().Add(h.cfg.RefreshTTL.Duration))
	response.OK(c, result)
}

func (h *Handler) UnlinkIdentity(c *gin.Context) {
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	if err := h.service.UnlinkIdentity(c.Request.Context(), principal.UserID, c.Param("provider")); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) SwitchTenant(c *gin.Context) {
	if !h.originAllowed(c) {
		response.Fail(c, apperror.Forbidden("origin is not allowed"))
		return
	}
	var input struct {
		TargetTenantID int64  `json:"target_tenant_id"`
		DeviceName     string `json:"device_name"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || input.TargetTenantID < 1 {
		response.Fail(c, apperror.Invalid("invalid tenant switch request"))
		return
	}
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	result, err := h.service.SwitchTenant(c.Request.Context(), principal.UserID, principal.SessionID, input.TargetTenantID, c.ClientIP(), c.Request.UserAgent(), input.DeviceName)
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.clearMFAChallengeCookie(c)
	h.setRefreshCookie(c, result.RefreshToken, time.Now().Add(h.cfg.RefreshTTL.Duration))
	response.OK(c, result)
}

func (h *Handler) MFASecurity(c *gin.Context) {
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	info, err := h.service.SecurityInfo(c.Request.Context(), principal.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, info)
}

func (h *Handler) AccountMFASetup(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	setup, err := h.service.SetupMFAForUser(c.Request.Context(), principal.UserID)
	if err != nil {
		h.mfaError(c, err)
		return
	}
	response.OK(c, setup)
}

func (h *Handler) AccountMFAConfirm(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req mfaConfirmRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Validate() != nil {
		response.Fail(c, apperror.Invalid("invalid MFA confirmation request"))
		return
	}
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	codes, err := h.service.ConfirmMFAForUser(c.Request.Context(), principal.UserID, req.Code)
	if err != nil {
		h.mfaError(c, err)
		return
	}
	h.clearRefreshCookie(c)
	response.OK(c, map[string]any{"recovery_codes": codes, "re_login_required": true})
}

func (h *Handler) AccountMFADisable(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Password == "" {
		response.Fail(c, apperror.Invalid("password is required"))
		return
	}
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	if err := h.service.DisableMFAForUser(c.Request.Context(), principal.UserID, req.Password); err != nil {
		response.Fail(c, err)
		return
	}
	h.clearRefreshCookie(c)
	response.OKNoData(c)
}

func (h *Handler) mfaError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrMFARateLimited):
		h.clearMFAChallengeCookie(c)
		response.Fail(c, apperror.New(apperror.CodeTooManyRequests, http.StatusTooManyRequests, "too many MFA attempts"))
	case errors.Is(err, ErrMFAChallengeInvalid), errors.Is(err, ErrMFACodeInvalid), errors.Is(err, ErrAccountDisabled):
		h.clearMFAChallengeCookie(c)
		response.Fail(c, apperror.New(apperror.CodeLoginFailed, http.StatusUnauthorized, "MFA verification failed"))
	case errors.Is(err, ErrMFAAlreadyEnabled), errors.Is(err, ErrMFANotEnabled):
		response.Fail(c, apperror.Conflict(err.Error()))
	default:
		response.Fail(c, apperror.As(err))
	}
}

func (h *Handler) OIDCProviders(c *gin.Context) {
	if h.oidc == nil {
		response.OK(c, []OIDCProviderView{})
		return
	}
	response.OK(c, h.oidc.Providers())
}

func (h *Handler) OIDCLogin(c *gin.Context) {
	if h.oidc == nil {
		response.Fail(c, apperror.NotFound("OIDC is not enabled"))
		return
	}
	provider := c.Param("provider")
	redirectURL, err := h.oidc.LoginURL(c.Request.Context(), provider, 0)
	if err != nil {
		oidc.ErrorRedirect(c.Writer, c.Request, h.oidc.FrontendBase(), "provider_unavailable")
		return
	}
	c.Redirect(http.StatusFound, redirectURL)
}

func (h *Handler) OIDCLink(c *gin.Context) {
	if h.oidc == nil {
		response.Fail(c, apperror.NotFound("OIDC is not enabled"))
		return
	}
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	redirectURL, err := h.oidc.LoginURL(c.Request.Context(), c.Param("provider"), principal.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, map[string]string{"url": redirectURL})
}

func (h *Handler) OIDCCallback(c *gin.Context) {
	if h.oidc == nil {
		response.Fail(c, apperror.NotFound("OIDC is not enabled"))
		return
	}
	provider := c.Param("provider")
	if providerError := c.Query("error"); providerError != "" {
		oidc.ErrorRedirect(c.Writer, c.Request, h.oidc.FrontendBase(), "provider_denied")
		return
	}
	result, err := h.oidc.Callback(c.Request.Context(), provider, c.Query("state"), c.Query("code"), c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		reason := "login_failed"
		if apperror.As(err).Code == apperror.CodeForbidden {
			reason = "identity_not_linked"
		}
		h.oidc.Logger().Warn("OIDC callback failed", "provider", provider, "error", err)
		oidc.ErrorRedirect(c.Writer, c.Request, h.oidc.FrontendBase(), reason)
		return
	}
	if result.LinkUserID != 0 {
		http.Redirect(c.Writer, c.Request, h.oidc.FrontendURL("/account/sessions?linked="+result.Provider), http.StatusFound)
		return
	}
	if result.Login == nil {
		oidc.ErrorRedirect(c.Writer, c.Request, h.oidc.FrontendBase(), "login_failed")
		return
	}
	if result.Login.MFARequired {
		h.clearRefreshCookie(c)
		h.setMFAChallengeCookie(c, result.Login.MFAChallengeToken)
		http.Redirect(c.Writer, c.Request, h.oidc.FrontendURL("/login/mfa"), http.StatusFound)
		return
	}
	h.clearMFAChallengeCookie(c)
	h.setRefreshCookie(c, result.Login.RefreshToken, time.Now().Add(h.cfg.RefreshTTL.Duration))
	http.Redirect(c.Writer, c.Request, h.oidc.FrontendURL("/"), http.StatusFound)
}

// RequireAuth rejects requests without a live access token and injects the
// principal into the request context.
func RequireAuth(service *Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := strings.TrimSpace(c.GetHeader("Authorization"))
		const prefix = "Bearer "
		if !strings.HasPrefix(header, prefix) {
			response.Fail(c, apperror.Unauthorized("authentication required"))
			return
		}
		info, err := service.Authenticate(c.Request.Context(), strings.TrimSpace(strings.TrimPrefix(header, prefix)))
		if err != nil {
			switch {
			case errors.Is(err, ErrSessionRevoked):
				response.Fail(c, apperror.New(apperror.CodeSessionRevoked, http.StatusUnauthorized, "session_revoked"))
			case errors.Is(err, ErrTokenExpired):
				response.Fail(c, apperror.New(apperror.CodeTokenExpired, http.StatusUnauthorized, "token_expired"))
			case errors.Is(err, ErrRefreshInvalid):
				response.Fail(c, apperror.New(apperror.CodeTokenInvalid, http.StatusUnauthorized, "access token is invalid"))
			default:
				response.Fail(c, err)
			}
			return
		}
		principal := contextx.Principal{
			UserID: info.UserID, TenantID: info.TenantID, SessionID: info.SessionID,
			Username: info.Username, Nickname: info.Nickname, Roles: info.Roles,
			IsSuper: info.IsSuper, PlatformSession: info.PlatformSession,
		}
		ctx := contextx.WithPrincipal(c.Request.Context(), principal)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
