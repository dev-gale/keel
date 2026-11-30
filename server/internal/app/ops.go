package app

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"strings"
	"time"

	"keel/server/internal/platform/observability"
)

const bearerPrefix = "Bearer "

// newOpsHandler guards ops endpoints (metrics/pprof). When an ops token is
// configured, requests must present it as a Bearer credential (constant-time
// comparison). Without a token only loopback clients are served, matching the
// startup validation that keeps untokenized listeners on loopback addresses.
func newOpsHandler(token string, handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !opsAuthorized(r, token) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="ops"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	})
}

func opsAuthorized(r *http.Request, token string) bool {
	if token == "" {
		return isLoopbackRemote(r)
	}
	provided := bearerCredential(r.Header.Get("Authorization"))
	if provided == "" {
		return false
	}
	providedSum := sha256.Sum256([]byte(provided))
	tokenSum := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(providedSum[:], tokenSum[:]) == 1
}

func bearerCredential(header string) string {
	if len(header) <= len(bearerPrefix) || !strings.EqualFold(header[:len(bearerPrefix)], bearerPrefix) {
		return ""
	}
	return strings.TrimSpace(header[len(bearerPrefix):])
}

func isLoopbackRemote(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func newMetricsHandler(metrics *observability.Metrics) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/metrics", metrics.Handler())
	return mux
}

// newPProfHandler registers the net/http/pprof handlers explicitly on a
// dedicated mux; http.DefaultServeMux is never served.
func newPProfHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return mux
}

func newOpsServer(addr, token string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           newOpsHandler(token, handler),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
}

func startOpsServer(server *http.Server, name string, logger *slog.Logger) {
	go func() {
		logger.Info(name+" listening", "addr", server.Addr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error(name+" server failed", "error", err)
		}
	}()
}
