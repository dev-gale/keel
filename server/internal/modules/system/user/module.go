package user

import (
	"log/slog"

	"gorm.io/gorm"

	"keel/server/internal/platform/datascope"
)

// Module exposes the shared user service and its REST handler.
type Module struct {
	Service *Service
	Handler *Handler
}

func NewModule(db *gorm.DB, scope *datascope.Resolver, sessions SessionRevoker, policy PolicyReloader, passwords Passwords, mfa MFAResetter, logger *slog.Logger) Module {
	repo := NewGormRepository(db)
	service := NewService(repo, repo, sessions, policy, passwords, mfa, logger)
	return Module{Service: service, Handler: NewHandler(service, scope)}
}
