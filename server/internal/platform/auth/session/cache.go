package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/shared/apperror"
)

const securityCacheTTL = time.Minute
const sessionIndexPrefix = "auth:session:"
const sessionIndexSuffix = ":access"
const accessPrefix = "auth:access:"
const revokedPrefix = "auth:revoked:"

func sessionIndex(id int64) string {
	return fmt.Sprintf("%s%d%s", sessionIndexPrefix, id, sessionIndexSuffix)
}
func userVersionKey(id int64) string    { return "sv:user:" + strconv.FormatInt(id, 10) }
func tenantVersionKey(id int64) string  { return "sv:tenant:" + strconv.FormatInt(id, 10) }
func sessionVersionKey(id int64) string { return "sv:session:" + strconv.FormatInt(id, 10) }

// Redis scripts do not roll back on command errors. SADD can fail on a key
// of the wrong type, so run it before SET and undo it if SET itself fails.
var publishAccess = redis.NewScript(`
if redis.call('GET', KEYS[3]) == '1' then
  redis.call('SET', KEYS[4], '1', 'PX', ARGV[2])
  return 0
end
local added = redis.call('SADD', KEYS[2], KEYS[1])
local result = redis.pcall('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
if result.err then
  if added == 1 then redis.call('SREM', KEYS[2], KEYS[1]) end
  return result
end
if redis.call('PTTL', KEYS[2]) < tonumber(ARGV[2]) then
  redis.call('PEXPIRE', KEYS[2], ARGV[2])
end
return 1
`)

// An in-flight cache miss or delayed worker must never overwrite a newer
// version. Compare decimal strings to preserve the full BIGINT range.
var cacheVersion = redis.NewScript(`
local prior = redis.call('GET', KEYS[1])
local next = ARGV[1]
if not prior or #prior < #next or (#prior == #next and prior <= next) then
  redis.call('SET', KEYS[1], next, 'PX', ARGV[2])
end
return 1
`)

var purgeAccess = redis.NewScript(`
redis.call('SET', KEYS[2], '1', 'PX', ARGV[1])
if redis.call('TYPE', KEYS[1]).ok ~= 'set' then
  redis.call('DEL', KEYS[1])
  return 1
end
local keys = redis.call('SMEMBERS', KEYS[1])
for _, key in ipairs(keys) do
  if string.sub(key, 1, #ARGV[2]) == ARGV[2] then
    local ttl = redis.call('PTTL', key)
    if ttl > 0 then
      redis.call('SET', ARGV[3] .. string.sub(key, #ARGV[2] + 1), '1', 'PX', ttl)
    end
    redis.call('DEL', key)
  end
end
redis.call('DEL', KEYS[1])
return 1
`)

type accessToken struct {
	raw  string
	info AccessTokenInfo
}

func (s *Service) newAccessToken(sess model.AuthSession, profile Profile, roles []string, super bool) (accessToken, error) {
	raw, err := s.tokens.NewToken()
	expires := time.Now().Add(s.cfg.AccessTTL.Duration)
	if sess.AbsoluteExpiresAt.Before(expires) {
		expires = sess.AbsoluteExpiresAt
	}
	return accessToken{raw, AccessTokenInfo{
		UserID: sess.UserID, TenantID: sess.TenantID, SessionID: sess.ID,
		UserSV: sess.UserSV, TenantSV: sess.TenantSV,
		Username: profile.User.Username, Nickname: profile.User.Nickname, Roles: roles, IsSuper: super,
		PlatformSession: sess.PlatformSession, ExpiresAt: expires,
	}}, err
}

func (s *Service) publish(ctx context.Context, access accessToken) (bool, error) {
	payload, err := json.Marshal(access.info)
	if err != nil {
		return false, err
	}
	ttl := time.Until(access.info.ExpiresAt).Milliseconds()
	if ttl <= 0 {
		return false, ErrTokenExpired
	}
	hash := s.tokens.Hash(access.raw)
	n, err := publishAccess.Run(ctx, s.redis, []string{
		accessPrefix + hash, sessionIndex(access.info.SessionID), sessionVersionKey(access.info.SessionID), revokedPrefix + hash,
	}, payload, ttl).Int()
	if err != nil || n == 0 {
		return false, err
	}
	// An interrupted publication remains visible to the database reconciler.
	updated := s.db.WithContext(database.WithControl(ctx)).Model(&model.AuthSession{}).
		Where("id = ? AND revoked_at IS NULL", access.info.SessionID).UpdateColumn("access_pending_at", nil)
	return updated.RowsAffected != 0, updated.Error
}

func (s *Service) clearSessionTokens(ctx context.Context, sessionID int64) error {
	return purgeAccess.Run(ctx, s.redis, []string{sessionIndex(sessionID), sessionVersionKey(sessionID)},
		securityCacheTTL.Milliseconds(), accessPrefix, revokedPrefix).Err()
}

func (s *Service) cacheSecurityVersion(ctx context.Context, key string, version int64, started time.Time) error {
	ttl := time.Until(started.Add(securityCacheTTL)).Milliseconds()
	if ttl <= 0 {
		return nil
	}
	return cacheVersion.Run(ctx, s.redis, []string{key}, version, ttl).Err()
}

func (s *Service) Authenticate(ctx context.Context, raw string) (AccessTokenInfo, error) {
	if raw == "" {
		return AccessTokenInfo{}, ErrRefreshInvalid
	}
	empty := AccessTokenInfo{}
	hash := s.tokens.Hash(raw)
	data, err := s.redis.Get(ctx, accessPrefix+hash).Bytes()
	if errors.Is(err, redis.Nil) {
		revoked, err := s.redis.Exists(ctx, revokedPrefix+hash).Result()
		if err != nil {
			return empty, authUnavailable(err)
		}
		if revoked != 0 {
			return empty, ErrSessionRevoked
		}
		return empty, ErrTokenExpired
	}
	if err != nil {
		return empty, authUnavailable(err)
	}
	var info AccessTokenInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return empty, authUnavailable(err)
	}
	if !info.ExpiresAt.After(time.Now()) {
		return empty, ErrTokenExpired
	}

	// The opaque access record supplies the IDs. Fetch all three versions in
	// the second round trip, including the session-level revocation marker.
	keys := []string{userVersionKey(info.UserID), tenantVersionKey(info.TenantID), sessionVersionKey(info.SessionID)}
	expected := []int64{info.UserSV, info.TenantSV, 0}
	cached, err := s.redis.MGet(ctx, keys...).Result()
	if err != nil {
		return empty, authUnavailable(err)
	}
	for i, value := range cached {
		if value != nil && value != strconv.FormatInt(expected[i], 10) {
			return empty, ErrSessionRevoked
		}
	}
	var started time.Time
	for i, value := range cached {
		if value != nil {
			continue
		}
		if started.IsZero() {
			started = time.Now()
		}
		version, err := s.readVersion(ctx, i, info)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return empty, ErrSessionRevoked
		}
		if err != nil {
			return empty, authUnavailable(err)
		}
		if err := s.cacheSecurityVersion(ctx, keys[i], version, started); err != nil {
			s.logger.Warn("cache session security version", "key", keys[i], "error", err)
		}
		if version != expected[i] {
			return empty, ErrSessionRevoked
		}
	}
	return info, nil
}

func (s *Service) readVersion(ctx context.Context, dimension int, info AccessTokenInfo) (int64, error) {
	db := s.db.WithContext(database.WithControl(ctx))
	switch dimension {
	case 0:
		var user model.User
		err := db.Select("security_version").Where("id = ? AND status = 'enabled'", info.UserID).First(&user).Error
		return user.SecurityVersion, err
	case 1:
		var tenant model.Tenant
		err := db.Select("security_version").Where("id = ? AND status = 'enabled' AND (expires_at IS NULL OR expires_at > now())", info.TenantID).First(&tenant).Error
		return tenant.SecurityVersion, err
	default:
		var sess model.AuthSession
		err := db.Select("revoked_at").Where("id = ? AND user_id = ? AND tenant_id = ? AND absolute_expires_at > now()", info.SessionID, info.UserID, info.TenantID).First(&sess).Error
		if sess.RevokedAt != nil {
			return 1, err
		}
		return 0, err
	}
}

func authUnavailable(err error) error {
	return apperror.Wrap(apperror.CodeUnavailable, 503, "authentication service unavailable", err)
}

// Reconcile scans session indexes left behind by interrupted publication or
// delivery, including indexes created by older deployments.
func (s *Service) Reconcile(ctx context.Context) error {
	ctx = database.WithControl(ctx)
	if err := s.reconcilePublications(ctx); err != nil {
		return err
	}
	keys := s.redis.Scan(ctx, 0, sessionIndexPrefix+"*"+sessionIndexSuffix, 200).Iterator()
	db := s.db.WithContext(ctx)
	for keys.Next(ctx) {
		id, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(keys.Val(), sessionIndexPrefix), sessionIndexSuffix), 10, 64)
		if err != nil || id < 1 {
			continue
		}
		var live int64
		if err := db.Model(&model.AuthSession{}).Where("id = ? AND revoked_at IS NULL AND absolute_expires_at > now()", id).Count(&live).Error; err != nil {
			return err
		}
		if live == 0 {
			if err := s.clearSessionTokens(ctx, id); err != nil {
				return err
			}
		}
	}
	return keys.Err()
}
