package auth

import (
	"keel/server/internal/config"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth/session"
	"keel/server/internal/platform/auth/token"
)

// TokenManager hashes opaque tokens. The concrete type lives in the token
// sub-package; this alias preserves the historical name.
type TokenManager = token.Manager

// NewTokenManager builds a TokenManager bound to a server secret.
func NewTokenManager(secret string) *TokenManager { return token.NewManager(secret) }

// buildMenuTree assembles the navigable menu tree.
func buildMenuTree(menus []model.Menu) []MenuNode { return session.BuildMenuTree(menus) }

// profileFrom projects a user, its role codes and its granted menus.
func profileFrom(user model.User, roles []string, menus []model.Menu, features config.Features) Profile {
	return session.ProfileFrom(user, roles, menus, features)
}
