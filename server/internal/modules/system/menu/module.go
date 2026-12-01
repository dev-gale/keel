package menu

import (
	"gorm.io/gorm"

	"keel/server/internal/platform/datascope"
)

// NewModule assembles the menu REST handler with its repository and service.
func NewModule(db *gorm.DB, scope *datascope.Resolver, policy AuthzReloader) *Handler {
	repo := NewGormRepository(db)
	return NewHandler(NewService(repo, repo, policy), scope)
}
