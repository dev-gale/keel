package role

import (
	"log/slog"

	"gorm.io/gorm"

	"keel/server/internal/platform/datascope"
)

// NewModule assembles the role REST handler with its repository and service.
func NewModule(db *gorm.DB, scope *datascope.Resolver, sessions SessionRevoker, policy PolicyReloader, logger *slog.Logger) *Handler {
	repo := NewGormRepository(db)
	return NewHandler(NewService(repo, repo, sessions, policy, logger), scope)
}
