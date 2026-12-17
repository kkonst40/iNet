package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kkonst40/svc-profile/internal/observability/metrics"
)

func TestMetricsMiddlewareRecordsRequests(t *testing.T) {
	stack := CreateStack(Logger, Recovery, Metrics)

	mux := http.NewServeMux()
	mux.Handle("GET /items/{id}", stack(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})))
	mux.Handle("GET /panic", stack(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})))

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/items/42", nil))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	metricsRec := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(metricsRec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := metricsRec.Body.String()

	for _, want := range []string{
		`http_requests_total{method="GET",route="/items/{id}",status="201"}`,
		`http_requests_total{method="GET",route="/panic",status="500"}`,
		`http_request_duration_seconds_count{method="GET",route="/items/{id}"}`,
		`http_request_duration_seconds_count{method="GET",route="/panic"}`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("metrics output does not contain %q", want)
		}
	}
}
