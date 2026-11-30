package aiintegration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"keel/server/internal/shared/apperror"
)

func TestParseSkill(t *testing.T) {
	const content = "---\r\nname: demo\r\ndescription: 'Quoted: description'\r\n---\r\n# Title\r\n"
	skill, err := parseSkill([]byte(content), "demo")
	if err != nil || skill.Name != "demo" || skill.Description != "Quoted: description" || skill.Content != content {
		t.Fatalf("parseSkill = %+v, %v", skill, err)
	}
	for _, invalid := range []string{"# no frontmatter", "---\nname: demo\ndescription: test", "---\nname: another\ndescription: test\n---", "---\nname: demo\n---"} {
		if _, err := parseSkill([]byte(invalid), "demo"); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestSkillsRejectTraversal(t *testing.T) {
	root := t.TempDir()
	skills := NewSkills(root)
	for _, name := range []string{"", "..", "../private", "a/b", `a\b`, "%2e%2e", "UPPER", "a_b", "a\n"} {
		_, err := skills.Get(name)
		if err == nil || apperror.As(err).HTTPStatus != http.StatusBadRequest {
			t.Errorf("Get(%q) = %v", name, err)
		}
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "SKILL.md"), []byte("---\nname: outside\ndescription: test\n---"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "outside")); err != nil {
		t.Fatal(err)
	}
	if _, err := skills.Get("outside"); err == nil {
		t.Fatal("Get followed a symlink outside of the skills root")
	}
	if items, err := skills.List(); err != nil || len(items) != 0 {
		t.Fatalf("List = %+v, %v", items, err)
	}
}

func TestRenderLLMs(t *testing.T) {
	content := renderLLMs(gin.RoutesInfo{{Method: "GET", Path: "/api/v1/users"}},
		map[string]RouteGroup{"GET /api/v1/users": {Group: "用户管理", Label: "用户列表"}},
		[]SkillSummary{{Name: "demo", Description: "Demo"}})
	for _, want := range []string{"# Keel", "## 文档", "deployment-notes.md", "latency-baseline.md", "## 公开接口", "/health/ready", "/llms.txt", "## 鉴权接口", "Bearer", "payload v1", "/mcp", "### 用户管理", "GET /api/v1/users", "## 操作技能", "[demo](/api/v1/skills/demo)"} {
		if !strings.Contains(content, want) {
			t.Errorf("llms.txt missing %q", want)
		}
	}
}

func TestMCPJSONRPC(t *testing.T) {
	mcp := NewMCP(ToolServices{
		Authorize: func(context.Context, string, string) error { return apperror.Forbidden("permission denied") },
		Readiness: func(context.Context) any { return gin.H{"status": "ok"} },
	}, []string{"https://project.example"})
	router := gin.New()
	mcp.Register(router, func(c *gin.Context) { c.Next() })
	for _, tc := range []struct {
		name, body, id  string
		status, rpcCode int
		verify          func(*testing.T, json.RawMessage)
	}{
		{"initialize", `{"jsonrpc":"2.0","id":"init","method":"initialize","params":{"protocolVersion":"2025-03-26"}}`, `"init"`, 200, 0, func(t *testing.T, result json.RawMessage) {
			var info struct {
				ProtocolVersion string
				Capabilities    map[string]json.RawMessage
				ServerInfo      struct{ Name string }
			}
			if err := json.Unmarshal(result, &info); err != nil || info.ProtocolVersion != legacyVersion || info.ServerInfo.Name != "keel-mcp" || info.Capabilities["tools"] == nil {
				t.Fatalf("initialize result = %s (%v)", result, err)
			}
		}},
		{"initialized", `{"jsonrpc":"2.0","method":"notifications/initialized"}`, ``, 202, 0, nil},
		{"list", `{"jsonrpc":"2.0","id":9007199254740993,"method":"tools/list"}`, `9007199254740993`, 200, 0, func(t *testing.T, result json.RawMessage) {
			var list struct{ Tools []tool }
			if err := json.Unmarshal(result, &list); err != nil || len(list.Tools) != 6 {
				t.Fatalf("tools list = %s (%v)", result, err)
			}
			for _, item := range list.Tools {
				if item.InputSchema.Type != "object" || item.InputSchema.Properties == nil || !item.Annotations.ReadOnlyHint {
					t.Errorf("invalid schema for %s", item.Name)
				}
			}
		}},
		{"call", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"get_system_status","arguments":{}}}`, `2`, 200, 0, func(t *testing.T, result json.RawMessage) {
			var out struct{ Content []struct{ Type, Text string } }
			if err := json.Unmarshal(result, &out); err != nil || len(out.Content) != 1 || out.Content[0].Type != "text" || out.Content[0].Text != `{"status":"ok"}` {
				t.Fatalf("tool result = %s (%v)", result, err)
			}
		}},
		{"permission", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_users"}}`, `3`, 200, -32003, nil},
		{"invalid args", `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"get_system_status","arguments":{"unexpected":true}}}`, `4`, 200, -32602, nil},
		{"bad json", `{`, `null`, 400, -32700, nil},
		{"invalid id", `{"jsonrpc":"2.0","id":true,"method":"tools/list"}`, `null`, 400, -32600, nil},
		{"unknown method", `{"jsonrpc":"2.0","id":5,"method":"other"}`, `5`, 200, -32601, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", w.Code, tc.status, w.Body)
			}
			if tc.status == 202 {
				if w.Body.Len() != 0 {
					t.Fatalf("expected empty notification response: %s", w.Body)
				}
				return
			}
			var reply struct {
				JSONRPC    string
				ID, Result json.RawMessage
				Error      *rpcError
			}
			if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || reply.JSONRPC != "2.0" || string(reply.ID) != tc.id {
				t.Fatalf("invalid envelope: %s (%v)", w.Body, err)
			}
			if tc.rpcCode != 0 && (reply.Error == nil || reply.Error.Code != tc.rpcCode) || tc.rpcCode == 0 && reply.Error != nil {
				t.Fatalf("error = %+v, want code %d", reply.Error, tc.rpcCode)
			}
			if tc.verify != nil {
				tc.verify(t, reply.Result)
			}
		})
	}
	for _, tc := range []struct {
		method, origin string
		code           int
	}{
		{http.MethodGet, "", http.StatusMethodNotAllowed},
		{http.MethodGet, "https://project.example", http.StatusMethodNotAllowed},
		{http.MethodPost, "https://other.example", http.StatusForbidden},
	} {
		req := httptest.NewRequest(tc.method, "https://other.example/mcp", nil)
		if tc.origin != "" {
			req.Header.Set("Origin", tc.origin)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Errorf("%s Origin=%q: status = %d, want %d", tc.method, tc.origin, w.Code, tc.code)
		}
	}
}
