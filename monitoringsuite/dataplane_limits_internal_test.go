package monitoringsuite

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang/snappy"
)

// The write-request limits are too high to exhaust reliably over HTTP in a
// test, so the handler is driven directly with small ones.
func TestDataPlaneRequestLimitPerStorage(t *testing.T) {
	limits := productDataPlaneLimits()
	limits.metricsRequests, limits.metricsRequestsWindow = 2, time.Hour
	limits.otlpRequests, limits.otlpRequestsWindow = 1, time.Hour
	dp := &dataPlane{logger: slog.New(slog.DiscardHandler), limits: limits}
	h := dp.handler()

	do := func(path, token string, body []byte) int {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		// The real product's 429 carries no Retry-After.
		if ra := rec.Header().Get("Retry-After"); ra != "" {
			t.Errorf("%s: Retry-After = %q, want none", path, ra)
		}
		return rec.Code
	}
	write := snappy.Encode(nil, nil) // an empty WriteRequest

	for i, want := range []int{http.StatusNoContent, http.StatusNoContent, http.StatusTooManyRequests} {
		if got := do("/prometheus/api/v1/write", "metrics-a", write); got != want {
			t.Errorf("metrics write %d = %d, want %d", i, got, want)
		}
	}
	if got := do("/prometheus/api/v1/write", "metrics-b", write); got != http.StatusNoContent {
		t.Errorf("metrics write on another storage = %d, want 204", got)
	}

	// Log and trace storages have their own limit, and one each.
	if got := do("/v1/logs", "logs-a", nil); got != http.StatusOK {
		t.Errorf("first logs write = %d, want 200", got)
	}
	if got := do("/v1/logs", "logs-a", nil); got != http.StatusTooManyRequests {
		t.Errorf("second logs write = %d, want 429", got)
	}
	if got := do("/v1/traces", "traces-a", nil); got != http.StatusOK {
		t.Errorf("first traces write = %d, want 200", got)
	}
}

func TestDataPlaneNoLimits(t *testing.T) {
	dp := &dataPlane{logger: slog.New(slog.DiscardHandler)}
	h := dp.handler()
	for i := range 100 {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/logs", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("write %d = %d, want 200", i, rec.Code)
		}
	}
}
