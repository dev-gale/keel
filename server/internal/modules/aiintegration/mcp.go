package aiintegration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"keel/server/internal/shared/apperror"
)

const (
	protocolVersion = "2025-06-18"
	legacyVersion   = "2025-03-26"
	maxMCPBody      = 64 << 10
)

type MCP struct {
	tools     []tool
	authorize func(context.Context, string, string) error
	origins   []string
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type callInput struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func (q callInput) Validate() error {
	if q.Name == "" {
		return apperror.Invalid("tool name is required")
	}
	return nil
}

func decodeObject(raw json.RawMessage, target any, strict bool) bool {
	if len(raw) == 0 {
		return true
	}
	if raw[0] != '{' {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if strict {
		decoder.DisallowUnknownFields()
	}
	return decoder.Decode(target) == nil
}

func validID(id json.RawMessage) bool {
	if len(id) == 0 {
		return true
	}
	return id[0] == '"' || id[0] == '-' || (id[0] >= '0' && id[0] <= '9')
}

func supportedProtocol(version string) bool {
	return version == protocolVersion || version == legacyVersion
}

func (m *MCP) validOrigin(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return true
	}
	if len(origins) != 1 {
		return false
	}
	origin := origins[0]
	u, err := url.Parse(origin)
	return err == nil && u.User == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http") &&
		origin == u.Scheme+"://"+u.Host && slices.Contains(m.origins, origin)
}

func (m *MCP) Register(router *gin.Engine, requireAuth gin.HandlerFunc) {
	originGuard := func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if !m.validOrigin(c.Request) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Next()
	}
	router.POST("/mcp", originGuard, requireAuth, m.Handle)
	router.GET("/mcp", originGuard, func(c *gin.Context) {
		c.Header("Allow", "POST")
		c.Status(http.StatusMethodNotAllowed)
	})
}

func (m *MCP) Handle(c *gin.Context) {
	reply := rpcResponse{JSONRPC: "2.0"}
	fail := func(status, code int, message string) {
		reply.Error = &rpcError{Code: code, Message: message}
		c.JSON(status, reply)
	}
	if version := c.GetHeader("MCP-Protocol-Version"); version != "" && !supportedProtocol(version) {
		fail(http.StatusBadRequest, -32600, "unsupported protocol version")
		return
	}
	if mediaType, _, err := mime.ParseMediaType(c.GetHeader("Content-Type")); err != nil || mediaType != "application/json" {
		fail(http.StatusUnsupportedMediaType, -32600, "Content-Type must be application/json")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxMCPBody))
	if err != nil {
		fail(http.StatusBadRequest, -32700, "unable to read JSON-RPC body")
		return
	}
	if !utf8.Valid(body) || !json.Valid(body) {
		fail(http.StatusBadRequest, -32700, "parse error")
		return
	}
	var input rpcRequest
	if !decodeObject(bytes.TrimSpace(body), &input, false) || input.JSONRPC != "2.0" || input.Method == "" || !validID(input.ID) {
		fail(http.StatusBadRequest, -32600, "invalid request")
		return
	}
	if len(input.ID) == 0 {
		// Notifications receive no reply and never dispatch to tools.
		c.Status(http.StatusAccepted)
		return
	}
	reply.ID = input.ID
	if len(input.Params) > 0 && input.Params[0] != '{' {
		fail(http.StatusOK, -32602, "params must be an object")
		return
	}
	switch input.Method {
	case "initialize":
		var params struct {
			Version string `json:"protocolVersion"`
		}
		if !decodeObject(input.Params, &params, false) {
			fail(http.StatusOK, -32602, "invalid initialize params")
			return
		}
		if !supportedProtocol(params.Version) {
			params.Version = protocolVersion
		}
		reply.Result = gin.H{
			"protocolVersion": params.Version,
			"capabilities":    gin.H{"tools": gin.H{}},
			"serverInfo":      gin.H{"name": "keel-mcp", "version": "1.0.0"},
		}
	case "ping":
		reply.Result = gin.H{}
	case "tools/list":
		reply.Result = gin.H{"tools": m.tools}
	case "tools/call":
		var params callInput
		if !decodeObject(input.Params, &params, false) || params.Validate() != nil {
			fail(http.StatusOK, -32602, "invalid tool call params")
			return
		}
		result, err := m.callTool(c.Request.Context(), params)
		if err != nil {
			appErr := apperror.As(err)
			code := -32603
			switch appErr.HTTPStatus {
			case http.StatusBadRequest:
				code = -32602
			case http.StatusForbidden:
				code = -32003
			case http.StatusNotFound:
				code = -32004
			}
			fail(http.StatusOK, code, appErr.Message)
			return
		}
		data, err := json.Marshal(result)
		if err != nil {
			fail(http.StatusOK, -32603, "unable to encode tool result")
			return
		}
		reply.Result = gin.H{"content": []gin.H{{"type": "text", "text": string(data)}}}
	default:
		fail(http.StatusOK, -32601, "method not found")
		return
	}
	c.JSON(http.StatusOK, reply)
}
