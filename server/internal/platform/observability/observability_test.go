package observability

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestSetupTracingDisabledIsNoop(t *testing.T) {
	shutdown, err := SetupTracing(context.Background(), TraceOptions{Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestTraceMiddlewareNamesRouteAndRecordsErrors(t *testing.T) {
	gin.SetMode(gin.TestMode)
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() {
		otel.SetTracerProvider(previous)
		_ = provider.Shutdown(context.Background())
	})

	router := gin.New()
	router.Use(TraceMiddleware("test-service"))
	router.GET("/api/v1/items/:id", func(c *gin.Context) {
		c.Status(http.StatusBadGateway)
	})

	request := httptest.NewRequest(http.MethodGet, "/api/v1/items/42", nil)
	request.Header.Set("X-Request-ID", "trace-test-request")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("expected one span, got %d", len(spans))
	}
	span := spans[0]
	if span.Name != "GET /api/v1/items/:id" {
		t.Fatalf("unexpected span name %q", span.Name)
	}
	attrs := map[attribute.Key]attribute.Value{}
	for _, item := range span.Attributes {
		attrs[item.Key] = item.Value
	}
	if attrs["http.route"].AsString() != "/api/v1/items/:id" {
		t.Fatalf("http.route missing: %#v", span.Attributes)
	}
	if attrs["http.response.status_code"].AsInt64() != http.StatusBadGateway {
		t.Fatalf("status code missing: %#v", span.Attributes)
	}
	if attrs["request.id"].AsString() != "trace-test-request" {
		t.Fatalf("request id missing: %#v", span.Attributes)
	}
}
