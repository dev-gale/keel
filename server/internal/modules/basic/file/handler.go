package file

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
	"keel/server/internal/shared/ginutil"
	"keel/server/internal/shared/pagination"
	"keel/server/internal/shared/response"
)

// Handler adapts HTTP requests to the file service.
type Handler struct {
	svc       *Service
	dataScope *datascope.Resolver
	redis     *redis.Client
	maxUpload int
}

func NewHandler(svc *Service, dataScope *datascope.Resolver, redisClient *redis.Client, maxUploadMB int) *Handler {
	return &Handler{svc: svc, dataScope: dataScope, redis: redisClient, maxUpload: maxUploadMB}
}

func (h *Handler) scopeFilter(c *gin.Context) (Filter, error) {
	scope, err := h.dataScope.RequestScope(c)
	if err != nil {
		return Filter{}, err
	}
	filter := Filter{ScopeCondition: "", ScopeConditionArg: nil}
	if !scope.All {
		condition, args := scope.UserCondition("scope_user")
		if condition == "" {
			return Filter{}, nil
		}
		filter.ScopeCondition = condition
		filter.ScopeConditionArg = args
	}
	return filter, nil
}

func (h *Handler) canAccess(c *gin.Context, id int64, filter Filter) (bool, error) {
	filter.TenantID = ginutil.TenantID(c, 1)
	count, err := h.svc.repo.CountAccessible(c.Request.Context(), filter.TenantID, id, filter)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (h *Handler) List(c *gin.Context) {
	filter, err := h.scopeFilter(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	p := pagination.Parse(c)
	filter.TenantID = ginutil.TenantID(c, 1)
	filter.Keyword = strings.TrimSpace(c.Query("keyword"))
	filter.FileType = c.Query("file_type")
	filter.Source = c.Query("source")
	filter.Provider = c.Query("provider")
	filter.ScanStatus = c.Query("scan_status")
	filter.Page = p.Page
	filter.PageSize = p.PageSize
	page, err := h.svc.repo.List(c.Request.Context(), filter)
	if err != nil {
		response.Fail(c, err)
		return
	}
	views := make([]View, 0, len(page.Items))
	for _, entry := range page.Items {
		views = append(views, toView(entry))
	}
	response.OK(c, response.PageData{Items: views, Total: page.Total, Page: p.Page, PageSize: p.PageSize})
}

func (h *Handler) Upload(c *gin.Context) {
	maxBytes := int64(h.maxUpload) * 1024 * 1024
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes+1024*1024)
	if err := c.Request.ParseMultipartForm(maxBytes); err != nil {
		response.Fail(c, apperror.Invalid("invalid or oversized multipart upload"))
		return
	}
	header, err := c.FormFile("file")
	if err != nil {
		response.Fail(c, apperror.Invalid("file is required"))
		return
	}
	content, err := header.Open()
	if err != nil {
		response.Fail(c, apperror.Invalid("open upload failed"))
		return
	}
	defer content.Close()
	principal := ginutil.Actor(c)
	source := c.PostForm("source")
	if source == "" {
		source = "user_upload"
	}
	opts := UploadOptions{Source: source, BizType: c.PostForm("biz_type"), BizID: c.PostForm("biz_id")}
	key, digest, release, okResp := h.beginIdempotency(c, content, opts)
	if okResp {
		return
	}
	if release != nil {
		defer release()
	}
	record, err := h.svc.Upload(c.Request.Context(), principal.TenantID, principal.UserID, header, content, opts)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if key != "" {
		h.storeIdempotency(c, key, digest, record)
	}
	response.Created(c, toView(*record))
}

func (h *Handler) beginIdempotency(c *gin.Context, content io.ReadSeeker, opts UploadOptions) (string, string, func(), bool) {
	idempotencyKey := c.GetHeader("Idempotency-Key")
	if idempotencyKey == "" {
		return "", "", nil, false
	}
	if len(idempotencyKey) > 128 {
		response.Fail(c, apperror.Invalid("invalid idempotency key"))
		return "", "", nil, true
	}
	principal := ginutil.Actor(c)
	hasher := sha256.New()
	if _, err := io.Copy(hasher, content); err != nil {
		response.Fail(c, apperror.Invalid("read upload failed"))
		return "", "", nil, true
	}
	if _, err := content.Seek(0, io.SeekStart); err != nil {
		response.Fail(c, apperror.Invalid("rewind upload failed"))
		return "", "", nil, true
	}
	digest := hex.EncodeToString(hasher.Sum(nil)) + "|" + opts.Source + "|" + opts.BizType + "|" + opts.BizID
	redisKey := fmt.Sprintf("idem:file:%d:%d:%s", principal.TenantID, principal.UserID, idempotencyKey)
	release := func() { h.redis.Del(c.Request.Context(), redisKey+":lock") }
	locked, err := h.redis.SetNX(c.Request.Context(), redisKey+":lock", "1", 5*time.Minute).Result()
	if err != nil {
		response.Fail(c, apperror.Wrap(apperror.CodeUnavailable, 503, "idempotency service unavailable", err))
		return "", "", nil, true
	}
	if !locked {
		response.Fail(c, apperror.Conflict("this idempotency key has already been used"))
		return "", "", nil, true
	}
	if cached, err := h.redis.Get(c.Request.Context(), redisKey).Bytes(); err == nil {
		storedDigest, _ := h.redis.Get(c.Request.Context(), redisKey+":digest").Result()
		if storedDigest != digest {
			release()
			response.Fail(c, apperror.Conflict("idempotency key was reused with a different request"))
			return "", "", nil, true
		}
		var existing Record
		if json.Unmarshal(cached, &existing) == nil {
			release()
			response.Created(c, toView(existing))
			return "", "", nil, true
		}
	}
	return redisKey, digest, release, false
}

func (h *Handler) storeIdempotency(c *gin.Context, key, digest string, record *Record) {
	payload, err := json.Marshal(record)
	if err != nil {
		return
	}
	pipe := h.redis.Pipeline()
	pipe.Set(c.Request.Context(), key, payload, 24*time.Hour)
	pipe.Set(c.Request.Context(), key+":digest", digest, 24*time.Hour)
	_, _ = pipe.Exec(c.Request.Context())
	h.redis.Del(c.Request.Context(), key+":lock")
}

func (h *Handler) Download(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Referrer-Policy", "no-referrer")
	query := downloadQuery{Tickets: c.Request.URL.Query()["ticket"]}
	if err := query.Validate(); err != nil {
		response.Fail(c, err)
		return
	}
	ctx := c.Request.Context()
	claims, err := h.consumeDownloadTicket(ctx, query.Tickets[0])
	if err != nil {
		response.Fail(c, err)
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || !claims.matches(ctx, id) {
		response.Fail(c, invalidDownloadTicket())
		return
	}
	// The ticket supplies the principal for tenant-aware storage and audit.
	ctx = contextx.WithPrincipal(ctx, contextx.Principal{UserID: claims.UserID, TenantID: claims.TenantID})
	c.Request = c.Request.WithContext(ctx)
	record, reader, err := h.svc.Open(ctx, claims.TenantID, id)
	if err != nil {
		if apperror.As(err).Code == apperror.CodeNotFound {
			err = invalidDownloadTicket()
		}
		response.Fail(c, err)
		return
	}
	defer reader.Close()
	c.Header("Content-Type", record.MIME)
	c.Header("Content-Length", strconv.FormatInt(record.SizeBytes, 10))
	c.Header("Content-Disposition", ContentDisposition(record.OriginalName))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "sandbox")
	c.Status(http.StatusOK)
	_, _ = io.Copy(c.Writer, reader)
}

func (h *Handler) RescanAll(c *gin.Context) {
	scope, err := h.dataScope.RequestScope(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	if !scope.All {
		response.Fail(c, apperror.Forbidden("data scope does not permit bulk rescan"))
		return
	}
	principal := ginutil.Actor(c)
	count, err := h.svc.RescanAll(c.Request.Context(), ginutil.TenantID(c, 1), principal.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, map[string]any{"queued": count})
}

func (h *Handler) Rescan(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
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
		response.Fail(c, apperror.NotFound("file not found"))
		return
	}
	principal := ginutil.Actor(c)
	record, err := h.svc.Rescan(c.Request.Context(), ginutil.TenantID(c, 1), id, principal.UserID)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toView(*record))
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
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
		response.Fail(c, apperror.NotFound("file not found"))
		return
	}
	principal := ginutil.Actor(c)
	if err := h.svc.Delete(c.Request.Context(), ginutil.TenantID(c, 1), id, principal.UserID); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}
