package audit

import (
	"context"

	"keel/server/internal/platform/datascope"
)

type Actor struct {
	TenantID int64
	UserID   int64
	Scope    datascope.Scope
}

func (s *Service) List(ctx context.Context, actor Actor, query LogFilter) (LogPage, error) {
	query.TenantID = actor.TenantID
	query.Scope = actor.Scope
	if query.Mine {
		query.UserID = actor.UserID
	}
	return s.repo.List(ctx, query)
}
