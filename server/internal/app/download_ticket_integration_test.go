package app

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"keel/server/internal/config"
	"keel/server/internal/modules/basic/audit"
	filemodule "keel/server/internal/modules/basic/file"
	"keel/server/internal/modules/basic/file/storage"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/middleware"
	"keel/server/internal/platform/payload"
	"keel/server/internal/shared/contextx"
)

const (
	issueDownloadRoute = "/api/v1/files/:id/download-ticket"
	downloadRoute      = "/api/v1/files/:id/download"
)

func TestX2DownloadRoutes(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	router := gin.New()
	router.Use(middleware.RequestLogger(logger, nil, nil))
	api := router.Group("/api/v1", payload.New(logger).Middleware(1<<20))
	protected := api.Group("", auth.RequireAuth(nil))
	filemodule.NewHandler(nil, nil, nil, 1).RegisterRoutes(api, protected)
	handler := middleware.CanonicalDownloadPath(router)
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{http.MethodPost, "/api/v1/files/1/download-ticket", http.StatusPreconditionRequired},
		{http.MethodGet, "/api/v1/files/1/download", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/files/1/download/?ticket=do-not-log", http.StatusUnauthorized},
		{http.MethodGet, "/api/v1/files/1/download?ticket=&ticket=do-not-log", http.StatusUnauthorized},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != tc.status {
			t.Fatalf("%s returned %d, want %d", tc.method, w.Code, tc.status)
		}
	}
	if !strings.Contains(logs.String(), downloadRoute) || strings.Contains(logs.String(), "do-not-log") {
		t.Fatal("expected a download route template in the request log")
	}
}

func TestX2DownloadTicketIntegration(t *testing.T) {
	f := setupX1(t, true)
	const content = "download ticket integration"
	store, err := storage.NewManager(config.StorageConfig{DefaultProvider: "local", LocalRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	objects := filemodule.NewStorageAdapter(store)
	repo := filemodule.NewGormRepository(f.db)
	createFile := func(scanStatus string) int64 {
		t.Helper()
		provider := objects.Default()
		key := uuid.NewString() + ".txt"
		if err := provider.Put(t.Context(), key, strings.NewReader(content), int64(len(content)), "text/plain"); err != nil {
			t.Fatal(err)
		}
		record := filemodule.Record{
			TenantID: f.tenant.ID, UploaderID: f.user.ID, Status: "active", ScanStatus: scanStatus,
			Provider: provider.Name(), Bucket: provider.Bucket(), ObjectKey: key, OriginalName: "x2.txt",
			MIME: "text/plain", Extension: "txt", SizeBytes: int64(len(content)), SHA256: "integration",
			FileType: "document", Source: "user_upload",
		}
		if err := repo.Create(t.Context(), &record); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.db.Unscoped().Delete(&model.File{}, record.ID).Error })
		return record.ID
	}
	clean, infected, pending := createFile(filemodule.ScanClean), createFile(filemodule.ScanInfected), createFile(filemodule.ScanPending)

	var requestLogs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&requestLogs, nil))
	auditService := audit.NewService(slog.Default(), audit.NewGormRepository(f.db))
	idPrefix := "x2-" + uuid.NewString()
	t.Cleanup(func() {
		auditService.Close()
		_ = f.db.Where("request_id LIKE ?", idPrefix+"%").Delete(&model.SysLog{}).Error
	})
	router := gin.New()
	router.Use(middleware.RequestID(), middleware.RequestLogger(logger, nil, nil), auditService.Middleware())
	transport := payload.New(logger)
	api := router.Group("/api/v1")
	api.POST("/auth/payload-key", transport.Handshake)
	api.Use(transport.Middleware(1 << 20))
	protected := api.Group("", auth.RequireAuth(f.auth), f.authz.Middleware())
	fileService := filemodule.NewService(repo, objects, nil, nil, logger, filemodule.Config{})
	filemodule.NewHandler(fileService, datascope.NewResolver(f.db), f.redis, 1).RegisterRoutes(api, protected)
	handler := middleware.CanonicalDownloadPath(router)
	peer := newDownloadPayloadPeer(t, handler, idPrefix+"-handshake")
	login := f.login(t, x1Password)
	issue := func(fileID int64, token string, wantStatus int) string {
		t.Helper()
		path := fmt.Sprintf("/api/v1/files/%d/download-ticket", fileID)
		reply := peer.post(t, handler, path, token, idPrefix+"-issue", wantStatus)
		if wantStatus != http.StatusOK {
			return ""
		}
		var envelope struct {
			Data struct{ Ticket string }
		}
		if err := json.Unmarshal(reply, &envelope); err != nil {
			t.Fatal(err)
		}
		ticket := envelope.Data.Ticket
		data, err := base64.RawURLEncoding.DecodeString(ticket)
		if err != nil || len(data) != 32 {
			t.Fatal("invalid issued ticket format")
		}
		return ticket
	}
	get := func(fileID int64, query string, requestID string, wantStatus int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/files/%d/download%s", fileID, query), nil)
		r.Header.Set("X-Request-ID", requestID)
		handler.ServeHTTP(w, r)
		if w.Code != wantStatus {
			t.Fatalf("download returned %d, want %d", w.Code, wantStatus)
		}
		return w
	}

	issue(clean, "", http.StatusUnauthorized)
	if err := f.authz.Reload(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	issue(clean, login.AccessToken, http.StatusForbidden)
	role := model.Role{Code: "x2_downloader", Name: "Downloader", Status: "enabled", DataScope: "self"}
	menu := model.Menu{Code: "x2_files", Name: "X2 Files", Type: "menu", Status: "enabled"}
	entry := model.API{Method: http.MethodPost, Path: issueDownloadRoute, Name: "Issue download ticket", Status: "enabled"}
	role.TenantID, menu.TenantID, entry.TenantID = f.tenant.ID, f.tenant.ID, f.tenant.ID
	for _, row := range []any{&role, &menu, &entry} {
		if err := f.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []any{
		&model.UserRole{TenantID: f.tenant.ID, UserID: f.user.ID, RoleID: role.ID},
		&model.RoleMenu{TenantID: f.tenant.ID, RoleID: role.ID, MenuID: menu.ID},
		&model.MenuAPI{TenantID: f.tenant.ID, MenuID: menu.ID, APIID: entry.ID},
	} {
		if err := f.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := f.authz.Reload(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	issue(infected, login.AccessToken, http.StatusConflict)
	issue(pending, login.AccessToken, http.StatusConflict)
	get(clean, "", idPrefix+"-missing", http.StatusUnauthorized)

	ticket := issue(clean, login.AccessToken, http.StatusOK)
	downloadID := idPrefix + "-download"
	w := get(clean, "/?ticket="+ticket, downloadID, http.StatusOK)
	if w.Body.String() != content || w.Header().Get(payload.Header) != "" || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Disposition") == "" {
		t.Fatal("expected an unencrypted, non-cacheable attachment with the file contents")
	}
	get(clean, "?ticket="+ticket, idPrefix+"-replay", http.StatusUnauthorized)
	wrongFile := issue(clean, login.AccessToken, http.StatusOK)
	get(infected, "?ticket="+wrongFile, idPrefix+"-wrong-file", http.StatusUnauthorized)
	get(clean, "?ticket="+wrongFile, idPrefix+"-consumed-on-mismatch", http.StatusUnauthorized)
	for _, principal := range []contextx.Principal{
		{UserID: f.user.ID + 1, TenantID: f.tenant.ID},
		{UserID: f.user.ID, TenantID: f.tenant.ID + 1},
	} {
		mismatched := issue(clean, login.AccessToken, http.StatusOK)
		r := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/files/%d/download?ticket=%s", clean, mismatched), nil)
		r.Header.Set("X-Request-ID", idPrefix+"-wrong-principal")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r.WithContext(contextx.WithPrincipal(r.Context(), principal)))
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("principal mismatch returned %d, want 401", w.Code)
		}
	}

	expired := issue(clean, login.AccessToken, http.StatusOK)
	if ttl, err := f.redis.PTTL(t.Context(), "dl:"+expired).Result(); err != nil || ttl <= 0 || ttl > 60*time.Second {
		t.Fatalf("unexpected download ticket TTL %s (%v)", ttl, err)
	}
	time.Sleep(61 * time.Second)
	get(clean, "?ticket="+expired, idPrefix+"-expired", http.StatusUnauthorized)

	auditService.Close()
	var row model.SysLog
	if err := f.db.Where("type = ? AND request_id = ?", audit.TypeRequest, downloadID).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if row.RoutePath != downloadRoute || row.TenantID != f.tenant.ID || row.UserID != f.user.ID || row.Status != http.StatusOK {
		t.Fatal("download audit is missing the redacted route or the ticket principal")
	}
	for _, value := range []string{ticket, wrongFile, expired} {
		if strings.Contains(requestLogs.String(), value) {
			t.Fatal("request logger recorded a plaintext download ticket")
		}
	}
	var requests, operations []model.SysLog
	if err := f.db.Where("type = ? AND request_id LIKE ?", audit.TypeRequest, idPrefix+"%").Find(&requests).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Where("type = ? AND request_id LIKE ?", audit.TypeOperation, idPrefix+"%").Find(&operations).Error; err != nil {
		t.Fatal(err)
	}
	if len(operations) == 0 {
		t.Fatal("missing operation audit for ticket issuance")
	}
	for _, req := range requests {
		if strings.Contains(req.RoutePath, "?") {
			t.Fatal("request audit recorded a query string")
		}
	}
	for _, op := range operations {
		if op.DetailJSON != "{}" {
			t.Fatal("operation audit included ticket issuance details")
		}
	}
}

type downloadPayloadPeer struct {
	id                string
	sequence          uint32
	request, response cipher.AEAD
}

func newDownloadPayloadPeer(t *testing.T, handler http.Handler, requestID string) *downloadPayloadPeer {
	t.Helper()
	private, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encoding := base64.RawURLEncoding
	body := fmt.Sprintf(`{"version":"v1","public_key":%q}`, encoding.EncodeToString(private.PublicKey().Bytes()))
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/payload-key", strings.NewReader(body))
	r.Header.Set("X-Request-ID", requestID)
	handler.ServeHTTP(w, r)
	var reply struct {
		ID  string `json:"key_id"`
		Key string `json:"public_key"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || w.Code != http.StatusOK {
		t.Fatalf("payload handshake returned %d (%v)", w.Code, err)
	}
	public, err := encoding.DecodeString(reply.Key)
	if err != nil {
		t.Fatal(err)
	}
	peer, err := ecdh.P256().NewPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	secret, err := private.ECDH(peer)
	if err != nil {
		t.Fatal(err)
	}
	salt, err := encoding.DecodeString(reply.ID)
	if err != nil {
		t.Fatal(err)
	}
	derive := func(direction string) cipher.AEAD {
		key, err := hkdf.Key(sha256.New, secret, salt, "keel/payload/v1 "+direction, 32)
		if err != nil {
			t.Fatal(err)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			t.Fatal(err)
		}
		aead, err := cipher.NewGCM(block)
		if err != nil {
			t.Fatal(err)
		}
		return aead
	}
	return &downloadPayloadPeer{id: reply.ID, request: derive("request"), response: derive("response")}
}

func (p *downloadPayloadPeer) post(t *testing.T, handler http.Handler, path, token, requestID string, status int) []byte {
	t.Helper()
	return p.requestWithoutBody(t, handler, http.MethodPost, path, token, requestID, status)
}

func (p *downloadPayloadPeer) requestWithoutBody(t *testing.T, handler http.Handler, method, path, token, requestID string, status int) []byte {
	t.Helper()
	var nonce [12]byte
	binary.BigEndian.PutUint32(nonce[8:], p.sequence)
	r := httptest.NewRequest(method, path, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Header.Set("X-Request-ID", requestID)
	aad := "keel/payload/v1\nrequest\n" + p.id + "\n" + method + "\n" + path + "\n" + r.Header.Get("Authorization") + "\n"
	proof := p.request.Seal(nil, nonce[:], nil, []byte(aad))
	r.Header.Set(payload.Header, fmt.Sprintf("v1.%s.%d.%s", p.id, p.sequence, base64.RawURLEncoding.EncodeToString(proof)))
	p.sequence++
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != status || w.Header().Get(payload.Header) != "v1" {
		t.Fatalf("ticket endpoint returned %d with payload header %q, want encrypted %d", w.Code, w.Header().Get(payload.Header), status)
	}
	plain, err := p.response.Open(nil, nonce[:], w.Body.Bytes(), []byte(fmt.Sprintf("%s\nresponse\n%d", aad, status)))
	if err != nil {
		t.Fatal(err)
	}
	return plain
}
