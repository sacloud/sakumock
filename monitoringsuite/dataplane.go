package monitoringsuite

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/golang/snappy"
	"github.com/sacloud/sakumock/core"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"

	logspb "go.opentelemetry.io/proto/otlp/logs/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

// dataPlane is the telemetry ingest listener: it accepts Prometheus remote-write
// (metrics) and OTLP/HTTP (logs, traces). Every request is decoded to validate
// its wire format — a malformed body is rejected with 400 — so the mock checks
// what is actually sent instead of blindly acking. There is no query side.
//
// This mirrors the sacloud-otel-collector `sacloud` exporter's data flow:
// metrics go out as remote-write, logs/traces as OTLP/HTTP. There is
// deliberately no OTLP /v1/metrics endpoint — metrics never travel that way.
//
// Unless --no-strict is set, the ingest limits of the real product apply per
// storage (dataplane_limits.go).
//
// The decoded payload is additionally logged and/or written as JSON only when
// --debug or a dump dir is set.
type dataPlane struct {
	server  *http.Server
	ln      net.Listener
	dumpDir string
	debug   bool
	logger  *slog.Logger
	seq     atomic.Uint64
	// limits are the product's ingest limits; nil (--no-strict) applies none.
	limits *dataPlaneLimits
}

func startDataPlane(cfg Config, logger *slog.Logger) (*dataPlane, error) {
	if cfg.DataPlaneDumpDir != "" {
		if err := os.MkdirAll(cfg.DataPlaneDumpDir, 0o755); err != nil {
			return nil, fmt.Errorf("create data plane dump dir %q: %w", cfg.DataPlaneDumpDir, err)
		}
	}
	fault, err := core.ParseFaultSpecs(cfg.DataPlaneFault, core.WithFaultErrorWriter(core.PlainTextFaultError))
	if err != nil {
		return nil, fmt.Errorf("data plane fault: %w", err)
	}
	ln, err := net.Listen("tcp", cfg.DataPlaneAddr)
	if err != nil {
		return nil, fmt.Errorf("data plane listen on %s: %w", cfg.DataPlaneAddr, err)
	}
	dp := &dataPlane{
		ln:      ln,
		dumpDir: cfg.DataPlaneDumpDir,
		debug:   cfg.Debug,
		logger:  logger,
	}
	if !cfg.NoStrict {
		dp.limits = productDataPlaneLimits()
	}
	// Fault injection outermost: like an infrastructure failure, an injected
	// fault can mask a would-be 429.
	limited := fault.Handler(core.RateLimitHandler(cfg.DataPlaneRateLimit, cfg.DataPlaneRateLimitWindow, core.PlainTextRateLimitError, dp.handler()))
	// A rate-limited request is not logged by the ingest handlers (most never
	// reach them), and nothing else answers 429, so the status identifies it.
	// An injected fault is not logged by them either, or is logged as the
	// success it replaced.
	logged := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := core.NewResponseRecorder(w)
		limited.ServeHTTP(rw, r)
		if rw.Faulted || rw.Status == http.StatusTooManyRequests {
			logger.Info("data plane request", core.RequestLogArgs(r, rw)...)
		}
	})
	dp.server = &http.Server{Handler: core.TraceHandler(cfg.Name(), core.LatencyHandler(cfg.DataPlaneLatency, logged))}
	go func() {
		if err := core.ServeListener(dp.server, ln, cfg.tls); err != nil && err != http.ErrServerClosed {
			logger.Error("data plane server stopped", "error", err)
		}
	}()
	logger.Info("telemetry data plane listening (ingest only)",
		"addr", ln.Addr().String(),
		"scheme", cfg.tls.Scheme(),
		"remote_write", "POST /prometheus/api/v1/write",
		"otlp_http", "POST /v1/{logs,traces}",
		"latency", cfg.DataPlaneLatency,
		"rate_limit", core.RateLimitHint(cfg.DataPlaneRateLimit, cfg.DataPlaneRateLimitWindow, ""),
		"fault", core.FaultHint(cfg.DataPlaneFault),
		"strict", !cfg.NoStrict,
		"dump_dir", cfg.DataPlaneDumpDir,
	)
	return dp, nil
}

// handler routes the ingest endpoints, each behind the per-storage request
// limit of its kind of storage.
func (dp *dataPlane) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /prometheus/api/v1/write",
		dp.limits.requestLimiter(true).Middleware(storageKey, dp.handleRemoteWrite))
	mux.HandleFunc("POST /v1/logs",
		dp.limits.requestLimiter(false).Middleware(storageKey, dp.handleOTLP("logs", func() proto.Message { return &logspb.LogsData{} },
			func(m proto.Message) int { return len(m.(*logspb.LogsData).ResourceLogs) }, logLines)))
	mux.HandleFunc("POST /v1/traces",
		dp.limits.requestLimiter(false).Middleware(storageKey, dp.handleOTLP("traces", func() proto.Message { return &tracepb.TracesData{} },
			func(m proto.Message) int { return len(m.(*tracepb.TracesData).ResourceSpans) }, spanLines)))
	return mux
}

// reject answers a request that failed validation or a limit: 400 unless the
// limit says otherwise.
func (dp *dataPlane) reject(w http.ResponseWriter, signal string, err error) {
	status := http.StatusBadRequest
	if le, ok := errors.AsType[*limitError](err); ok {
		status = le.status
	}
	dp.logger.Warn("data plane rejected", "signal", signal, "status", status, "error", err)
	http.Error(w, err.Error(), status)
}

func (dp *dataPlane) Addr() string {
	if dp == nil {
		return ""
	}
	return dp.ln.Addr().String()
}

// Close stops the data plane listener. It is nil-safe.
func (dp *dataPlane) Close() {
	if dp == nil {
		return
	}
	_ = dp.server.Close()
}

// observing reports whether received payloads are logged or dumped, on top of
// the validation decoding that always happens.
func (dp *dataPlane) observing() bool { return dp.debug || dp.dumpDir != "" }

func (dp *dataPlane) handleRemoteWrite(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	_ = r.Body.Close()
	if err != nil {
		http.Error(w, "read body", http.StatusBadRequest)
		return
	}
	// The metrics payload limit is on the compressed size, as received.
	err = dp.limits.checkPayload(len(body))
	var req *rwRequest
	if err == nil {
		req, err = decodeRemoteWrite(body)
	}
	if err == nil {
		err = dp.limits.checkRemoteWrite(req, time.Now())
	}
	if err != nil {
		dp.reject(w, "metrics-remotewrite", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
	dp.record("metrics-remotewrite", len(body), req, len(req.Timeseries))
}

// handleOTLP returns a handler for an OTLP/HTTP signal. The request body is an
// Export<Signal>ServiceRequest, which is wire-compatible with the otlp <Signal>Data
// message (both carry the resource list at field 1), so it is decoded into the
// latter — avoiding the collector service packages that would link gRPC. A
// malformed body is rejected with 400. lines lists the payload's log records
// or spans for the limits.
func (dp *dataPlane) handleOTLP(signal string, newMsg func() proto.Message, count func(proto.Message) int, lines func(proto.Message) []otlpLine) http.HandlerFunc {
	lineLimiter := dp.limits.lineLimiter()
	maxRaw := 0
	if dp.limits != nil {
		maxRaw = dp.limits.maxPayload
	}
	return func(w http.ResponseWriter, r *http.Request) {
		isJSON := strings.Contains(r.Header.Get("Content-Type"), "json")
		gzipped := strings.Contains(r.Header.Get("Content-Encoding"), "gzip")
		body, err := io.ReadAll(r.Body)
		_ = r.Body.Close()
		var m proto.Message
		if err == nil {
			m, err = decodeOTLP(body, newMsg, isJSON, gzipped, maxRaw)
		}
		var ls []otlpLine
		if err == nil && dp.limits != nil {
			ls = lines(m)
			err = dp.limits.checkLines(ls, time.Now())
		}
		if err != nil {
			dp.reject(w, "otlp-"+signal, err)
			return
		}
		if !lineLimiter.allow(storageKey(r), len(ls)) {
			// Logged with the other rate-limited requests (startDataPlane).
			http.Error(w, "rate limit exceeded: lines", http.StatusTooManyRequests)
			return
		}
		// OTLP/HTTP success: 200 with an (empty) Export<Signal>ServiceResponse.
		if isJSON {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
		} else {
			w.Header().Set("Content-Type", "application/x-protobuf")
			w.WriteHeader(http.StatusOK)
		}
		dp.record("otlp-"+signal, len(body), m, count(m))
	}
}

func decodeRemoteWrite(body []byte) (*rwRequest, error) {
	raw, err := snappy.Decode(nil, body)
	if err != nil {
		return nil, fmt.Errorf("snappy decode: %w", err)
	}
	return parseRemoteWrite(raw)
}

// decodeOTLP decodes an OTLP/HTTP body. A positive maxRaw is the limit on its
// uncompressed size.
func decodeOTLP(body []byte, newMsg func() proto.Message, isJSON, gzipped bool, maxRaw int) (proto.Message, error) {
	raw := body
	if gzipped {
		zr, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, fmt.Errorf("gzip: %w", err)
		}
		defer func() { _ = zr.Close() }()
		var src io.Reader = zr
		if maxRaw > 0 {
			// One byte over is enough to tell; do not inflate the rest.
			src = io.LimitReader(zr, int64(maxRaw)+1)
		}
		if raw, err = io.ReadAll(src); err != nil {
			return nil, fmt.Errorf("gzip: %w", err)
		}
	}
	if maxRaw > 0 && len(raw) > maxRaw {
		return nil, &limitError{http.StatusRequestEntityTooLarge,
			fmt.Sprintf("uncompressed payload exceeds the limit of %d bytes", maxRaw)}
	}
	m := newMsg()
	var err error
	if isJSON {
		err = protojson.Unmarshal(raw, m)
	} else {
		err = proto.Unmarshal(raw, m)
	}
	if err != nil {
		return nil, err
	}
	return m, nil
}

// record reports a received payload: an Info line per request (so a local user
// sees telemetry arriving) and, when --debug or a dump dir is set, the full
// payload logged and/or written as JSON. Validation already happened in the
// handler; this only reports what was received.
func (dp *dataPlane) record(signal string, nbytes int, v any, count int) {
	dp.logger.Info("data plane received", "signal", signal, "bytes", nbytes, "items", count)
	if !dp.observing() {
		return
	}
	js, err := marshalJSON(v)
	if err != nil {
		dp.logger.Warn("data plane marshal failed", "signal", signal, "error", err)
		return
	}
	if dp.debug {
		dp.logger.Debug("data plane payload", "signal", signal, "json", string(js))
	}
	if dp.dumpDir != "" {
		name := fmt.Sprintf("%s-%06d.json", signal, dp.seq.Add(1))
		if err := os.WriteFile(filepath.Join(dp.dumpDir, name), append(js, '\n'), 0o644); err != nil {
			dp.logger.Warn("data plane dump failed", "file", name, "error", err)
		}
	}
}

func marshalJSON(v any) ([]byte, error) {
	if m, ok := v.(proto.Message); ok {
		return protojson.Marshal(m)
	}
	return json.Marshal(v)
}

// ---- Prometheus remote-write decoding (protowire, no generated code) ----
//
// WriteRequest{ repeated TimeSeries timeseries = 1 }
// TimeSeries{ repeated Label labels = 1; repeated Sample samples = 2 }
// Label{ string name = 1; string value = 2 }
// Sample{ double value = 1; int64 timestamp = 2 }

type rwSample struct {
	Value       float64 `json:"value"`
	TimestampMs int64   `json:"timestamp_ms"`
}

type rwSeries struct {
	Labels  map[string]string `json:"labels"`
	Samples []rwSample        `json:"samples"`
}

type rwRequest struct {
	Timeseries []rwSeries `json:"timeseries"`
}

func parseRemoteWrite(b []byte) (*rwRequest, error) {
	req := &rwRequest{Timeseries: []rwSeries{}}
	err := eachField(b, func(num protowire.Number, typ protowire.Type, b []byte) (int, error) {
		if num == 1 && typ == protowire.BytesType {
			v, n := protowire.ConsumeBytes(b)
			if n < 0 {
				return 0, protowire.ParseError(n)
			}
			ts, err := parseTimeSeries(v)
			if err != nil {
				return 0, err
			}
			req.Timeseries = append(req.Timeseries, ts)
			return n, nil
		}
		return skipField(num, typ, b)
	})
	return req, err
}

func parseTimeSeries(b []byte) (rwSeries, error) {
	s := rwSeries{Labels: map[string]string{}, Samples: []rwSample{}}
	err := eachField(b, func(num protowire.Number, typ protowire.Type, b []byte) (int, error) {
		switch {
		case num == 1 && typ == protowire.BytesType: // Label
			v, n := protowire.ConsumeBytes(b)
			if n < 0 {
				return 0, protowire.ParseError(n)
			}
			name, val, err := parseLabel(v)
			if err != nil {
				return 0, err
			}
			s.Labels[name] = val
			return n, nil
		case num == 2 && typ == protowire.BytesType: // Sample
			v, n := protowire.ConsumeBytes(b)
			if n < 0 {
				return 0, protowire.ParseError(n)
			}
			sample, err := parseSample(v)
			if err != nil {
				return 0, err
			}
			s.Samples = append(s.Samples, sample)
			return n, nil
		default:
			return skipField(num, typ, b)
		}
	})
	return s, err
}

func parseLabel(b []byte) (name, value string, err error) {
	err = eachField(b, func(num protowire.Number, typ protowire.Type, b []byte) (int, error) {
		if typ == protowire.BytesType && (num == 1 || num == 2) {
			v, n := protowire.ConsumeBytes(b)
			if n < 0 {
				return 0, protowire.ParseError(n)
			}
			if num == 1 {
				name = string(v)
			} else {
				value = string(v)
			}
			return n, nil
		}
		return skipField(num, typ, b)
	})
	return name, value, err
}

func parseSample(b []byte) (rwSample, error) {
	var s rwSample
	err := eachField(b, func(num protowire.Number, typ protowire.Type, b []byte) (int, error) {
		switch {
		case num == 1 && typ == protowire.Fixed64Type: // double value
			v, n := protowire.ConsumeFixed64(b)
			if n < 0 {
				return 0, protowire.ParseError(n)
			}
			s.Value = math.Float64frombits(v)
			return n, nil
		case num == 2 && typ == protowire.VarintType: // int64 timestamp (ms)
			v, n := protowire.ConsumeVarint(b)
			if n < 0 {
				return 0, protowire.ParseError(n)
			}
			s.TimestampMs = int64(v)
			return n, nil
		default:
			return skipField(num, typ, b)
		}
	})
	return s, err
}

// eachField walks the protobuf fields in b, calling fn with the field number,
// wire type, and the bytes starting at the field value; fn returns how many
// bytes it consumed for the value.
func eachField(b []byte, fn func(num protowire.Number, typ protowire.Type, b []byte) (int, error)) error {
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return protowire.ParseError(n)
		}
		b = b[n:]
		consumed, err := fn(num, typ, b)
		if err != nil {
			return err
		}
		b = b[consumed:]
	}
	return nil
}

func skipField(num protowire.Number, typ protowire.Type, b []byte) (int, error) {
	n := protowire.ConsumeFieldValue(num, typ, b)
	if n < 0 {
		return 0, protowire.ParseError(n)
	}
	return n, nil
}
