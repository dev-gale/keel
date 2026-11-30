package file

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
	"keel/server/internal/shared/ginutil"
	"keel/server/internal/shared/response"
)

const downloadTicketTTL = 60 * time.Second
const downloadTicketPrefix = "dl:"

type downloadTicketClaims struct {
	TenantID int64 `json:"tenant_id"`
	UserID   int64 `json:"user_id"`
	FileID   int64 `json:"file_id"`
}

func (h *Handler) IssueDownloadTicket(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	principal := ginutil.Actor(c)
	if principal.UserID <= 0 || principal.TenantID <= 0 {
		response.Fail(c, apperror.Unauthorized("authentication required"))
		return
	}
	filter, err := h.scopeFilter(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	allowed, err := h.canAccess(c, id, filter)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if !allowed {
		response.Fail(c, fileNotFound())
		return
	}
	record, err := h.svc.repo.Get(ctx, principal.TenantID, id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if record.ScanStatus != ScanClean {
		response.Fail(c, notApproved())
		return
	}

	claims := downloadTicketClaims{TenantID: principal.TenantID, UserID: principal.UserID, FileID: id}
	data, err := json.Marshal(claims)
	if err != nil {
		response.Fail(c, apperror.Internal(err))
		return
	}
	var random [downloadTicketSize]byte
	rand.Read(random[:])
	ticket := downloadTicketEncoding.EncodeToString(random[:])
	stored, err := h.redis.SetNX(ctx, downloadTicketPrefix+ticket, data, downloadTicketTTL).Result()
	if err != nil || !stored {
		response.Fail(c, downloadTicketsUnavailable())
		return
	}
	response.OK(c, gin.H{"ticket": ticket})
}

func (h *Handler) consumeDownloadTicket(ctx context.Context, ticket string) (downloadTicketClaims, error) {
	var claims downloadTicketClaims
	data, err := h.redis.GetDel(ctx, downloadTicketPrefix+ticket).Bytes()
	if errors.Is(err, redis.Nil) {
		return claims, invalidDownloadTicket()
	}
	if err != nil {
		return claims, downloadTicketsUnavailable()
	}
	if err := json.Unmarshal(data, &claims); err != nil {
		return claims, invalidDownloadTicket()
	}
	return claims, nil
}

func (claims downloadTicketClaims) matches(ctx context.Context, fileID int64) bool {
	if claims.FileID != fileID || claims.FileID <= 0 || claims.UserID <= 0 || claims.TenantID <= 0 {
		return false
	}
	principal, ok := contextx.PrincipalFrom(ctx)
	return !ok || (principal.UserID == claims.UserID && principal.TenantID == claims.TenantID)
}

func downloadTicketsUnavailable() error {
	return apperror.New(apperror.CodeUnavailable, http.StatusServiceUnavailable, "download ticket service unavailable")
}
