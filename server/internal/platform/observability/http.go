package observability

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type handlerObservationKey struct{}

type handlerObservation struct {
	route    string
	status   int
	panicked bool
}

func (m *Metrics) WrapHTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		state := handlerObservation{route: "unmatched"}
		returned := false
		defer func() {
			outcome := "success"
			switch {
			case !returned || state.panicked || state.status >= 500:
				outcome = "failure"
			case r.Context().Err() != nil:
				outcome = "canceled"
			case r.Method == http.MethodOptions && state.status == http.StatusNoContent:
				outcome = "preflight"
			case state.status >= 400:
				outcome = "rejected"
			case state.status == 0:
				// Gin's automatic redirects bypass the middleware chain.
				outcome = "redirect"
			}
			m.handlerLatency.WithLabelValues(httpMethod(r.Method), state.route, outcome).Observe(time.Since(start).Seconds())
		}()
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), handlerObservationKey{}, &state)))
		returned = true
	})
}

// HandlerRoute runs first, so it can read the final status even after a short circuit.
func HandlerRoute(c *gin.Context) {
	state, _ := c.Request.Context().Value(handlerObservationKey{}).(*handlerObservation)
	if state != nil {
		if route := c.FullPath(); route != "" {
			state.route = route
		}
		defer func() { state.status = c.Writer.Status() }()
	}
	c.Next()
}

func MarkHandlerPanic(ctx context.Context) {
	if state, _ := ctx.Value(handlerObservationKey{}).(*handlerObservation); state != nil {
		state.panicked = true
	}
}

func httpMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		return method
	default:
		return "OTHER"
	}
}
