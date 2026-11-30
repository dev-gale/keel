package app

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"keel/server/internal/platform/observability"
)

func noopHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
}

func TestOpsHandlerWithoutTokenAllowsLoopbackOnly(t *testing.T) {
	handler := newOpsHandler("", noopHandler())

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.RemoteAddr = "127.0.0.1:40000"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("loopback request without token: got %d want %d", rec.Code, http.StatusOK)
	}

	req = httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.RemoteAddr = "192.168.1.10:40000"
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("non-loopback request without token: got %d want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestOpsHandlerBearerToken(t *testing.T) {
	handler := newOpsHandler("ops-secret-token", noopHandler())
	cases := []struct {
		name   string
		header string
		want   int
	}{
		{"missing header", "", http.StatusUnauthorized},
		{"wrong token", "Bearer nope", http.StatusUnauthorized},
		{"basic scheme", "Basic dXNlcjpwYXNz", http.StatusUnauthorized},
		{"case-insensitive scheme", "bearer ops-secret-token", http.StatusOK},
		{"correct token", "Bearer ops-secret-token", http.StatusOK},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		req.RemoteAddr = "10.1.2.3:40000" // non-loopback clients pass only with the token
		if tc.header != "" {
			req.Header.Set("Authorization", tc.header)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s: got %d want %d", tc.name, rec.Code, tc.want)
		}
	}
}

func TestMetricsEndpointTokenAuth(t *testing.T) {
	handler := newOpsHandler("ops-secret-token", newMetricsHandler(observability.NewMetrics()))
	server := httptest.NewServer(handler)
	defer server.Close()

	resp, err := http.Get(server.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("metrics without token: got %d want %d", resp.StatusCode, http.StatusUnauthorized)
	}
	resp.Body.Close()

	req, err := http.NewRequest(http.MethodGet, server.URL+"/metrics", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer ops-secret-token")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metrics with token: got %d want %d", resp.StatusCode, http.StatusOK)
	}
}

func TestPProfHandlerEndpoints(t *testing.T) {
	handler := newOpsHandler("", newPProfHandler())
	for _, path := range []string{"/debug/pprof/", "/debug/pprof/cmdline", "/debug/pprof/symbol"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = "127.0.0.1:40000"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: got %d want %d", path, rec.Code, http.StatusOK)
		}
	}

	// The dedicated mux must not expose anything beyond the pprof handlers.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:40000"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unregistered pprof path: got %d want %d", rec.Code, http.StatusNotFound)
	}
}
