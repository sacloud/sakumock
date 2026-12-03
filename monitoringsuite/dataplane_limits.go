package monitoringsuite

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
	"google.golang.org/protobuf/proto"

	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"

	"github.com/sacloud/sakumock/core"
)

// dataPlaneLimits are the ingest limits of the real product, applied per
// storage unless --no-strict is set. The values are the published ones:
// https://manual.sakura.ad.jp/cloud/appliance/monitoring-suite/about.html
//
// The manual does not say how a violation is answered. The mock answers 429
// (without Retry-After, as the real product does) for the rate limits, 413 for
// an oversized payload and 400 for an oversized line or an out-of-range
// timestamp, rejecting the request as a whole.
type dataPlaneLimits struct {
	// Metrics storage: write requests per window.
	metricsRequests       float64
	metricsRequestsWindow time.Duration
	// Log and trace storages: write requests and lines (log records, spans)
	// per window.
	otlpRequests       float64
	otlpRequestsWindow time.Duration
	otlpLines          float64
	otlpLinesWindow    time.Duration

	// maxPayload is the size of one request: as received (compressed) for
	// metrics, uncompressed for logs and traces.
	maxPayload int
	// maxLine is the size of one log record or span, together with the
	// resource and scope it inherits its metadata from.
	maxLine int

	// Accepted timestamps, relative to the time of the request.
	metricsMaxFuture time.Duration
	otlpMaxPast      time.Duration
	otlpMaxFuture    time.Duration
}

// productDataPlaneLimits returns the limits published for the real product.
func productDataPlaneLimits() *dataPlaneLimits {
	return &dataPlaneLimits{
		metricsRequests:       600,
		metricsRequestsWindow: time.Minute,
		otlpRequests:          50,
		otlpRequestsWindow:    time.Second,
		otlpLines:             1000,
		otlpLinesWindow:       time.Second,
		maxPayload:            5 << 20,
		maxLine:               1 << 20,
		metricsMaxFuture:      48 * time.Hour,
		otlpMaxPast:           72 * time.Hour,
		otlpMaxFuture:         time.Hour,
	}
}

// limitError is a request rejected by a data plane limit, with the status it
// is answered with.
type limitError struct {
	status  int
	message string
}

func (e *limitError) Error() string { return e.message }

// requestLimiter returns the per-storage write-request limiter of a metrics
// storage (metrics true) or of a log/trace storage. It is nil, which limits
// nothing, when l is nil.
func (l *dataPlaneLimits) requestLimiter(metrics bool) *core.RateLimiter {
	if l == nil {
		return nil
	}
	events, window := l.otlpRequests, l.otlpRequestsWindow
	if metrics {
		events, window = l.metricsRequests, l.metricsRequestsWindow
	}
	return core.NewRateLimiter(events,
		core.WithRateLimitWindow(window),
		core.WithRateLimitErrorWriter(productRateLimitError))
}

// productRateLimitError answers a product rate limit. The real product sends
// no Retry-After, so the one core.RateLimiter sets is dropped.
func productRateLimitError(w http.ResponseWriter, status int, message string) {
	w.Header().Del("Retry-After")
	http.Error(w, message, status)
}

// lineLimiter returns the per-storage line limiter of a log/trace storage, or
// nil when l is nil.
func (l *dataPlaneLimits) lineLimiter() *keyedLimiter {
	if l == nil || l.otlpLines <= 0 {
		return nil
	}
	return &keyedLimiter{
		limit:    rate.Limit(l.otlpLines / l.otlpLinesWindow.Seconds()),
		burst:    int(l.otlpLines),
		limiters: map[string]*rate.Limiter{},
	}
}

// checkPayload rejects a payload of n bytes over the limit.
func (l *dataPlaneLimits) checkPayload(n int) error {
	if l == nil || n <= l.maxPayload {
		return nil
	}
	return &limitError{http.StatusRequestEntityTooLarge,
		fmt.Sprintf("payload size %d bytes exceeds the limit of %d bytes", n, l.maxPayload)}
}

// checkRemoteWrite rejects a remote-write request carrying a sample too far in
// the future.
func (l *dataPlaneLimits) checkRemoteWrite(req *rwRequest, now time.Time) error {
	if l == nil {
		return nil
	}
	latest := now.Add(l.metricsMaxFuture).UnixMilli()
	for _, ts := range req.Timeseries {
		for _, s := range ts.Samples {
			if s.TimestampMs > latest {
				return &limitError{http.StatusBadRequest,
					fmt.Sprintf("sample timestamp %s is more than %s in the future",
						time.UnixMilli(s.TimestampMs).UTC().Format(time.RFC3339), l.metricsMaxFuture)}
			}
		}
	}
	return nil
}

// otlpLine is what the limits look at in one log record or span. Its size
// includes the resource and scope: their attributes are metadata of every
// line under them, which the line size limit counts.
type otlpLine struct {
	size     int
	unixNano uint64 // 0 when the record carries no timestamp
	// timeRequired rejects a line without a timestamp.
	timeRequired bool
}

// checkLines rejects a log/trace request with an oversized line, a timestamp
// outside the accepted range or a missing timestamp where one is required.
func (l *dataPlaneLimits) checkLines(lines []otlpLine, now time.Time) error {
	if l == nil {
		return nil
	}
	earliest, latest := now.Add(-l.otlpMaxPast), now.Add(l.otlpMaxFuture)
	for _, line := range lines {
		if line.size > l.maxLine {
			return &limitError{http.StatusBadRequest,
				fmt.Sprintf("line size %d bytes exceeds the limit of %d bytes", line.size, l.maxLine)}
		}
		if line.unixNano == 0 {
			if line.timeRequired {
				return &limitError{http.StatusBadRequest,
					"log record has neither time_unix_nano nor observed_time_unix_nano"}
			}
			continue
		}
		ts := time.Unix(0, int64(line.unixNano))
		if ts.Before(earliest) || ts.After(latest) {
			return &limitError{http.StatusBadRequest,
				fmt.Sprintf("timestamp %s is outside the accepted range (%s in the past to %s in the future)",
					ts.UTC().Format(time.RFC3339), l.otlpMaxPast, l.otlpMaxFuture)}
		}
	}
	return nil
}

// logLines lists the log records of an OTLP logs payload. A record without a
// time falls back to its observed time, as OTLP defines, and the real product
// stores it at that time. It answers 400 to a record with neither.
func logLines(m proto.Message) []otlpLine {
	var lines []otlpLine
	for _, rl := range m.(*logspb.LogsData).GetResourceLogs() {
		resource := proto.Size(rl.GetResource())
		for _, sl := range rl.GetScopeLogs() {
			inherited := resource + proto.Size(sl.GetScope())
			for _, rec := range sl.GetLogRecords() {
				ts := rec.GetTimeUnixNano()
				if ts == 0 {
					ts = rec.GetObservedTimeUnixNano()
				}
				lines = append(lines, otlpLine{size: inherited + proto.Size(rec), unixNano: ts, timeRequired: true})
			}
		}
	}
	return lines
}

// spanLines lists the spans of an OTLP traces payload, timed by their start.
func spanLines(m proto.Message) []otlpLine {
	var lines []otlpLine
	for _, rs := range m.(*tracepb.TracesData).GetResourceSpans() {
		resource := proto.Size(rs.GetResource())
		for _, ss := range rs.GetScopeSpans() {
			inherited := resource + proto.Size(ss.GetScope())
			for _, span := range ss.GetSpans() {
				lines = append(lines, otlpLine{size: inherited + proto.Size(span), unixNano: span.GetStartTimeUnixNano()})
			}
		}
	}
	return lines
}

// storageKey identifies the storage a data plane request writes to. The real
// product has one endpoint per storage; the mock serves them all on one
// listener and does not authenticate, so the presented credential (an access
// key belongs to one storage) stands in for the storage. Requests without a
// credential share one bucket.
func storageKey(r *http.Request) string {
	if auth := r.Header.Get("Authorization"); auth != "" {
		return auth
	}
	return "_anonymous"
}

// keyedLimiter is a token bucket per key that can take several tokens at once,
// which core.RateLimiter (one token per request) cannot.
type keyedLimiter struct {
	limit rate.Limit
	burst int

	mu       sync.Mutex
	limiters map[string]*rate.Limiter
}

// allow takes n tokens from the bucket of key and reports whether it held
// them. A nil limiter allows everything.
func (kl *keyedLimiter) allow(key string, n int) bool {
	if kl == nil {
		return true
	}
	kl.mu.Lock()
	l, ok := kl.limiters[key]
	if !ok {
		l = rate.NewLimiter(kl.limit, kl.burst)
		kl.limiters[key] = l
	}
	kl.mu.Unlock()
	return l.AllowN(time.Now(), n)
}
