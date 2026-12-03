package monitoringsuite_test

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"testing"
	"time"

	"github.com/golang/snappy"
	"google.golang.org/protobuf/proto"

	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"

	"github.com/sacloud/sakumock/monitoringsuite"
)

// postAs posts like post, presenting token as the storage's access key.
func postAs(t *testing.T, url, token string, header http.Header, body []byte) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header = header.Clone()
	if req.Header == nil {
		req.Header = http.Header{}
	}
	if req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/x-protobuf")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func logsBody(t *testing.T, records ...*logspb.LogRecord) []byte {
	t.Helper()
	b, err := proto.Marshal(&logspb.LogsData{ResourceLogs: []*logspb.ResourceLogs{{
		ScopeLogs: []*logspb.ScopeLogs{{LogRecords: records}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func logRecord(body string, ts time.Time) *logspb.LogRecord {
	rec := &logspb.LogRecord{Body: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: body}}}
	if !ts.IsZero() {
		rec.TimeUnixNano = uint64(ts.UnixNano())
	}
	return rec
}

// bigResource is a resource with one attribute of n bytes.
func bigResource(n int) *resourcepb.Resource {
	return &resourcepb.Resource{Attributes: []*commonpb.KeyValue{{
		Key:   "big",
		Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: string(make([]byte, n))}},
	}}}
}

func spansBody(t *testing.T, spans ...*tracepb.Span) []byte {
	t.Helper()
	b, err := proto.Marshal(&tracepb.TracesData{ResourceSpans: []*tracepb.ResourceSpans{{
		ScopeSpans: []*tracepb.ScopeSpans{{Spans: spans}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func gzipBytes(t *testing.T, b []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// dataPlaneCase is one request and the status it gets with the product limits
// applied; without them (--no-strict) every case is accepted.
type dataPlaneCase struct {
	name   string
	path   string
	header http.Header
	body   func(t *testing.T) []byte
	strict int
	ok     int
}

func TestDataPlaneStrictLimits(t *testing.T) {
	now := time.Now()
	const mib = 1 << 20
	manyRecords := func(n int) []*logspb.LogRecord {
		recs := make([]*logspb.LogRecord, n)
		for i := range recs {
			recs[i] = logRecord("x", now)
		}
		return recs
	}
	cases := []dataPlaneCase{
		{
			name: "metrics payload over 5MiB compressed",
			path: "/prometheus/api/v1/write",
			// Padding puts the body over the limit however well it compresses.
			body: func(t *testing.T) []byte {
				return append(snappy.Encode(nil, encodeRemoteWrite("up", 1, now.UnixMilli())), make([]byte, 5*mib)...)
			},
			strict: http.StatusRequestEntityTooLarge,
			ok:     http.StatusBadRequest, // not a limit: the padding is not valid snappy
		},
		{
			name: "metrics sample more than 48h in the future",
			path: "/prometheus/api/v1/write",
			body: func(t *testing.T) []byte {
				return snappy.Encode(nil, encodeRemoteWrite("up", 1, now.Add(49*time.Hour).UnixMilli()))
			},
			strict: http.StatusBadRequest,
			ok:     http.StatusNoContent,
		},
		{
			name: "metrics sample in the past is accepted",
			path: "/prometheus/api/v1/write",
			body: func(t *testing.T) []byte {
				return snappy.Encode(nil, encodeRemoteWrite("up", 1, now.Add(-30*24*time.Hour).UnixMilli()))
			},
			strict: http.StatusNoContent,
			ok:     http.StatusNoContent,
		},
		{
			name: "logs payload over 5MiB uncompressed",
			path: "/v1/logs",
			body: func(t *testing.T) []byte {
				recs := make([]*logspb.LogRecord, 6)
				for i := range recs {
					recs[i] = logRecord(string(make([]byte, mib-1024)), now)
				}
				return logsBody(t, recs...)
			},
			strict: http.StatusRequestEntityTooLarge,
			ok:     http.StatusOK,
		},
		{
			name:   "logs payload over 5MiB once inflated",
			path:   "/v1/logs",
			header: http.Header{"Content-Encoding": {"gzip"}},
			body: func(t *testing.T) []byte {
				recs := make([]*logspb.LogRecord, 6)
				for i := range recs {
					recs[i] = logRecord(string(make([]byte, mib-1024)), now)
				}
				return gzipBytes(t, logsBody(t, recs...))
			},
			strict: http.StatusRequestEntityTooLarge,
			ok:     http.StatusOK,
		},
		{
			name: "log line over 1MiB",
			path: "/v1/logs",
			body: func(t *testing.T) []byte {
				return logsBody(t, logRecord(string(make([]byte, mib+1)), now))
			},
			strict: http.StatusBadRequest,
			ok:     http.StatusOK,
		},
		{
			// Resource attributes are metadata of every line under them.
			name: "small log line under a resource over 1MiB",
			path: "/v1/logs",
			body: func(t *testing.T) []byte {
				b, err := proto.Marshal(&logspb.LogsData{ResourceLogs: []*logspb.ResourceLogs{{
					Resource:  bigResource(mib + 1),
					ScopeLogs: []*logspb.ScopeLogs{{LogRecords: []*logspb.LogRecord{logRecord("small", now)}}},
				}}})
				if err != nil {
					t.Fatal(err)
				}
				return b
			},
			strict: http.StatusBadRequest,
			ok:     http.StatusOK,
		},
		{
			name: "small span under a resource over 1MiB",
			path: "/v1/traces",
			body: func(t *testing.T) []byte {
				b, err := proto.Marshal(&tracepb.TracesData{ResourceSpans: []*tracepb.ResourceSpans{{
					Resource: bigResource(mib + 1),
					ScopeSpans: []*tracepb.ScopeSpans{{Spans: []*tracepb.Span{
						{Name: "small", StartTimeUnixNano: uint64(now.UnixNano())},
					}}},
				}}})
				if err != nil {
					t.Fatal(err)
				}
				return b
			},
			strict: http.StatusBadRequest,
			ok:     http.StatusOK,
		},
		{
			name: "log older than 72h",
			path: "/v1/logs",
			body: func(t *testing.T) []byte {
				return logsBody(t, logRecord("old", now.Add(-73*time.Hour)))
			},
			strict: http.StatusBadRequest,
			ok:     http.StatusOK,
		},
		{
			name: "log more than 1h in the future",
			path: "/v1/logs",
			body: func(t *testing.T) []byte {
				return logsBody(t, logRecord("future", now.Add(2*time.Hour)))
			},
			strict: http.StatusBadRequest,
			ok:     http.StatusOK,
		},
		{
			name: "log with only an observed timestamp is accepted",
			path: "/v1/logs",
			body: func(t *testing.T) []byte {
				rec := logRecord("observed", time.Time{})
				rec.ObservedTimeUnixNano = uint64(now.UnixNano())
				return logsBody(t, rec)
			},
			strict: http.StatusOK,
			ok:     http.StatusOK,
		},
		{
			name: "log with only an observed timestamp older than 72h",
			path: "/v1/logs",
			body: func(t *testing.T) []byte {
				rec := logRecord("observed-old", time.Time{})
				rec.ObservedTimeUnixNano = uint64(now.Add(-73 * time.Hour).UnixNano())
				return logsBody(t, rec)
			},
			strict: http.StatusBadRequest,
			ok:     http.StatusOK,
		},
		{
			name: "log without any timestamp",
			path: "/v1/logs",
			body: func(t *testing.T) []byte {
				return logsBody(t, logRecord("untimed", time.Time{}))
			},
			strict: http.StatusBadRequest,
			ok:     http.StatusOK,
		},
		{
			name: "more than 1000 log lines in a second",
			path: "/v1/logs",
			body: func(t *testing.T) []byte {
				return logsBody(t, manyRecords(1001)...)
			},
			strict: http.StatusTooManyRequests,
			ok:     http.StatusOK,
		},
		{
			name: "span older than 72h",
			path: "/v1/traces",
			body: func(t *testing.T) []byte {
				return spansBody(t, &tracepb.Span{Name: "old", StartTimeUnixNano: uint64(now.Add(-73 * time.Hour).UnixNano())})
			},
			strict: http.StatusBadRequest,
			ok:     http.StatusOK,
		},
		{
			name: "more than 1000 spans in a second",
			path: "/v1/traces",
			body: func(t *testing.T) []byte {
				spans := make([]*tracepb.Span, 1001)
				for i := range spans {
					spans[i] = &tracepb.Span{Name: "s", StartTimeUnixNano: uint64(now.UnixNano())}
				}
				return spansBody(t, spans...)
			},
			strict: http.StatusTooManyRequests,
			ok:     http.StatusOK,
		},
	}

	for _, mode := range []struct {
		name     string
		noStrict bool
	}{{"strict", false}, {"no-strict", true}} {
		t.Run(mode.name, func(t *testing.T) {
			srv := monitoringsuite.NewTestServer(monitoringsuite.Config{
				EnableDataPlane: true,
				DataPlaneAddr:   "127.0.0.1:0",
				NoStrict:        mode.noStrict,
			})
			defer srv.Close()
			for i, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					want := c.strict
					if mode.noStrict {
						want = c.ok
					}
					// A storage of its own per case, so no case spends another's quota.
					token := "case-" + string(rune('a'+i))
					if code := postAs(t, "http://"+srv.DataPlaneAddr()+c.path, token, c.header, c.body(t)); code != want {
						t.Errorf("status = %d, want %d", code, want)
					}
				})
			}
		})
	}
}

// The line quota is per storage: one storage using it up leaves another's
// untouched, while the same storage stays limited.
func TestDataPlaneLineLimitPerStorage(t *testing.T) {
	srv := monitoringsuite.NewTestServer(monitoringsuite.Config{
		EnableDataPlane: true,
		DataPlaneAddr:   "127.0.0.1:0",
	})
	defer srv.Close()
	url := "http://" + srv.DataPlaneAddr() + "/v1/logs"

	recs := make([]*logspb.LogRecord, 1000)
	for i := range recs {
		recs[i] = logRecord("x", time.Now())
	}
	full := logsBody(t, recs...)

	if code := postAs(t, url, "storage-a", nil, full); code != http.StatusOK {
		t.Fatalf("first 1000 lines status = %d, want 200", code)
	}
	// 1000 lines refill in a second; another 1000 right away cannot fit.
	if code := postAs(t, url, "storage-a", nil, full); code != http.StatusTooManyRequests {
		t.Errorf("second 1000 lines on the same storage status = %d, want 429", code)
	}
	if code := postAs(t, url, "storage-b", nil, full); code != http.StatusOK {
		t.Errorf("1000 lines on another storage status = %d, want 200", code)
	}
}
