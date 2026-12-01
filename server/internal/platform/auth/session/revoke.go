package session

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/outbox"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
)

type purgeEvent struct {
	SessionIDs []int64 `json:"session_ids,omitempty"`
	UserIDs    []int64 `json:"user_ids,omitempty"`
}

func (s *Service) enqueuePurge(ctx context.Context, event purgeEvent) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	return outbox.NewRepository(s.db).Enqueue(ctx, outbox.Event{Kind: outbox.SessionPurgeRedis, Payload: payload})
}

// Logout revokes just the selected session.
func (s *Service) Logout(ctx context.Context, sessionID int64, reason string) error {
	return s.logout(ctx, 0, sessionID, reason)
}

func (s *Service) RevokeSession(ctx context.Context, userID, sessionID int64) error {
	return s.logout(ctx, userID, sessionID, "user_revoked")
}

func (s *Service) logout(ctx context.Context, userID, sessionID int64, reason string) error {
	return uow.Do(s.db, ctx, func(txCtx context.Context) error {
		tx, _ := uow.Tx(txCtx)
		query := tx.Clauses(clause.Locking{Strength: "UPDATE"})
		if userID != 0 {
			query = query.Where("user_id = ?", userID)
		}
		var sess model.AuthSession
		if err := query.First(&sess, sessionID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				if userID == 0 {
					return nil
				}
				return apperror.NotFound("session not found")
			}
			return err
		}
		return s.revokeOne(txCtx, ctx, &sess, reason, time.Now())
	})
}

func (s *Service) revokeOne(txCtx, ctx context.Context, sess *model.AuthSession, reason string, now time.Time) error {
	tx, _ := uow.Tx(txCtx)
	if sess.RevokedAt == nil {
		if err := tx.Model(sess).Updates(map[string]any{"revoked_at": now, "revoke_reason": reason}).Error; err != nil {
			return err
		}
	}
	if err := revokeRefreshTokens(tx, []int64{sess.ID}, now); err != nil {
		return err
	}
	if err := s.enqueuePurge(txCtx, purgeEvent{SessionIDs: []int64{sess.ID}}); err != nil {
		return err
	}
	uow.AfterCommit(txCtx, func() {
		s.tryRedis(ctx, func(ctx context.Context) error { return s.clearSessionTokens(ctx, sess.ID) })
	})
	return nil
}

func (s *Service) compensatePublication(ctx context.Context, id int64, cause error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	s.logger.Warn("publish access token", "session_id", id, "error", cause)
	if err := s.Logout(ctx, id, "access_publication_failed"); err != nil {
		s.logger.Error("compensate access token publication", "session_id", id, "error", err)
	}
	return ErrSessionRevoked
}

func (s *Service) enforceSessionLimit(ctx context.Context, sess model.AuthSession, keep int) error {
	tx, _ := uow.Tx(ctx)
	var ids []int64
	if err := tx.Model(&model.AuthSession{}).
		Where("user_id = ? AND revoked_at IS NULL AND absolute_expires_at > now()", sess.UserID).
		Order("created_at DESC, id DESC").Offset(max(keep, 0)).Pluck("id", &ids).Error; err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	revoked, err := revokeBatch(tx, "id = ANY(CAST(? AS text)::bigint[])", "session_limit", time.Now(), int64Array(ids))
	if err != nil || len(revoked) == 0 {
		return err
	}
	return s.enqueuePurge(ctx, purgeEvent{SessionIDs: revoked})
}

func (s *Service) RevokeUserSessions(ctx context.Context, userID int64, reason string) (RevokeResult, error) {
	return s.RevokeUsersSessions(ctx, []int64{userID}, reason)
}

// RevokeUsersSessions locks users in ID order, sharing the lock used by Issue.
func (s *Service) RevokeUsersSessions(ctx context.Context, userIDs []int64, reason string) (RevokeResult, error) {
	if len(userIDs) == 0 {
		return RevokeResult{}, nil
	}
	var result RevokeResult
	err := uow.Do(s.db, ctx, func(txCtx context.Context) error {
		tx, _ := uow.Tx(txCtx)
		var users []model.User
		if err := tx.Unscoped().Select("id", "security_version").
			Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", userIDs).Order("id").Find(&users).Error; err != nil {
			return err
		}
		if len(users) == 0 {
			return gorm.ErrRecordNotFound
		}
		var ids []int64
		for _, user := range users {
			ids = append(ids, user.ID)

		}
		if err := tx.Unscoped().Model(&model.User{}).Where("id IN ?", ids).
			UpdateColumn("security_version", gorm.Expr("security_version + 1")).Error; err != nil {
			return err
		}
		revoked, err := revokeBatch(tx, "user_id = ANY(CAST(? AS text)::bigint[])", reason, time.Now(), int64Array(ids))
		if err != nil {
			return err
		}
		if err := s.enqueuePurge(txCtx, purgeEvent{UserIDs: ids}); err != nil {
			return err
		}
		result = RevokeResult{Revoked: len(revoked), PendingPurge: true}
		uow.AfterCommit(txCtx, func() {
			s.tryRedis(ctx, func(ctx context.Context) error {
				return s.refreshVersions(ctx, purgeEvent{UserIDs: ids})
			})
		})
		return nil
	})
	if err != nil {
		return RevokeResult{}, err
	}
	return result, nil
}

func revokeBatch(tx *gorm.DB, predicate, reason string, now time.Time, args ...any) ([]int64, error) {
	var ids []int64
	err := tx.Raw(`WITH target AS (
		SELECT id FROM auth_sessions WHERE revoked_at IS NULL AND `+predicate+`
		ORDER BY id FOR UPDATE
	)
	UPDATE auth_sessions AS s SET revoked_at = ?, revoke_reason = ?, updated_at = ?
	FROM target WHERE s.id = target.id RETURNING s.id`, append(args, now, reason, now)...).Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	return ids, revokeRefreshTokens(tx, ids, now)
}

func (s *Service) reconcilePublications(ctx context.Context) error {
	// Allow in-flight post-commit hooks to publish before treating the
	// missing acknowledgement as an interrupted issuance.
	before := time.Now().Add(-time.Minute)
	var sessions []model.AuthSession
	return s.db.WithContext(ctx).Select("id").Where("revoked_at IS NULL AND access_pending_at < ?", before).
		FindInBatches(&sessions, 200, func(_ *gorm.DB, _ int) error {
			for _, pending := range sessions {
				if err := uow.Do(s.db, ctx, func(txCtx context.Context) error {
					tx, _ := uow.Tx(txCtx)
					var sess model.AuthSession
					err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
						Where("revoked_at IS NULL AND access_pending_at < ?", before).First(&sess, pending.ID).Error
					if errors.Is(err, gorm.ErrRecordNotFound) {
						return nil
					}
					if err != nil {
						return err
					}
					return s.revokeOne(txCtx, ctx, &sess, "access_publication_interrupted", time.Now())
				}); err != nil {
					return err
				}
			}
			return nil
		}).Error
}

func revokeRefreshTokens(tx *gorm.DB, ids []int64, now time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	// Passing IDs as a single PostgreSQL array keeps the statement below the
	// parameter limit even for a user with many sessions.
	return tx.Model(&model.AuthRefreshToken{}).Where("session_id = ANY(CAST(? AS text)::bigint[]) AND revoked_at IS NULL", int64Array(ids)).
		Update("revoked_at", now).Error
}

type int64Array []int64

func (a int64Array) Value() (driver.Value, error) {
	buf := []byte{'{'}
	for i, id := range a {
		if i > 0 {
			buf = append(buf, ',')
		}
		buf = strconv.AppendInt(buf, id, 10)
	}
	return string(append(buf, '}')), nil
}

func (s *Service) tryRedis(ctx context.Context, fn func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	if err := fn(ctx); err != nil {
		s.logger.Warn("apply session revocation to Redis", "error", err)
	}
}

func (s *Service) refreshVersions(ctx context.Context, event purgeEvent) error {
	started := time.Now()
	db := s.db.WithContext(ctx)
	if len(event.UserIDs) == 0 {
		return nil
	}
	var users []model.User
	if err := db.Unscoped().Select("id", "security_version").Where("id IN ?", event.UserIDs).Find(&users).Error; err != nil {
		return err
	}
	_, err := s.redis.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		for _, user := range users {
			ttl := time.Until(started.Add(securityCacheTTL)).Milliseconds()
			if ttl > 0 {
				cacheVersion.Eval(ctx, pipe, []string{userVersionKey(user.ID)}, user.SecurityVersion, ttl)
			}
		}
		return nil
	})
	return err
}

func (s *Service) HandlePurge(ctx context.Context, message outbox.Event) error {
	var event purgeEvent
	if err := json.Unmarshal(message.Payload, &event); err != nil {
		return err
	}
	if err := s.refreshVersions(ctx, event); err != nil {
		return err
	}
	db := s.db.WithContext(ctx)
	query := db.Model(&model.AuthSession{}).Where("revoked_at IS NOT NULL")
	switch {
	case len(event.UserIDs) > 0:
		query = query.Where("user_id IN ?", event.UserIDs)
	case len(event.SessionIDs) > 0:
		query = query.Where("id IN ?", event.SessionIDs)
	default:
		return fmt.Errorf("session purge event %d has no target", message.ID)
	}
	var sessions []model.AuthSession
	return query.Select("id").FindInBatches(&sessions, 200, func(_ *gorm.DB, _ int) error {
		for _, sess := range sessions {
			if err := s.clearSessionTokens(ctx, sess.ID); err != nil {
				return err
			}
		}
		return nil
	}).Error
}
