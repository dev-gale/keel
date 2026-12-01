package authz

import "keel/server/internal/platform/outbox"

func (s *Service) OutboxHandlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{outbox.AuthzReload: s.HandleReload}
}
