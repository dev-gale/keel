package auth

import "github.com/gin-gonic/gin"

// RegisterPayloadHandshake mounts the entry point before the API group uses payload middleware.
func RegisterPayloadHandshake(api *gin.RouterGroup, handshake gin.HandlerFunc) {
	api.POST("/auth/payload-key", handshake)
}

// RegisterRoutes mounts the public and authenticated account endpoints. Account
// operations require authentication, not a business API permission.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	authGroup := api.Group("/auth")
	authGroup.POST("/login", h.Login)
	authGroup.POST("/refresh", h.Refresh)
	authGroup.GET("/captcha", h.Captcha)
	authGroup.GET("/mfa/challenge", h.MFAChallengeInfo)
	authGroup.POST("/mfa/setup", h.MFASetup)
	authGroup.POST("/mfa/confirm", h.MFAConfirm)
	authGroup.POST("/mfa/enroll/setup", h.MFASetup)
	authGroup.POST("/mfa/enroll/confirm", h.MFAConfirm)
	authGroup.POST("/mfa/verify", h.MFAVerify)
	authGroup.POST("/mfa/recovery", h.MFARecovery)
	authGroup.GET("/oidc/providers", h.OIDCProviders)
	authGroup.GET("/oidc/:provider/login", h.OIDCLogin)
	authGroup.GET("/oidc/:provider/callback", h.OIDCCallback)

	authProtected := authGroup.Group("")
	authProtected.Use(RequireAuth(h.service))
	authProtected.GET("/me", h.Me)
	authProtected.POST("/logout", h.Logout)
	authProtected.GET("/sessions", h.Sessions)
	authProtected.DELETE("/sessions/:id", h.RevokeSession)
	authProtected.PUT("/password", h.ChangePassword)
	authProtected.GET("/security", h.MFASecurity)
	authProtected.DELETE("/oidc/:provider/link", h.UnlinkIdentity)
	authProtected.POST("/account/mfa/setup", h.AccountMFASetup)
	authProtected.POST("/account/mfa/confirm", h.AccountMFAConfirm)
	authProtected.DELETE("/account/mfa", h.AccountMFADisable)
	authProtected.POST("/oidc/:provider/link", h.OIDCLink)
}
