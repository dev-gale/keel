package position

import (
	"gorm.io/gorm"

	"keel/server/internal/platform/datascope"
)

// NewModule assembles the position REST handler with its repository and service.
func NewModule(db *gorm.DB, scope *datascope.Resolver) *Handler {
	repo := NewGormRepository(db)
	return NewHandler(NewService(repo), scope)
}
