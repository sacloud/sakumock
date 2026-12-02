package monitoringsuite_test

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang/snappy"

	"github.com/sacloud/sakumock/core"
	"github.com/sacloud/sakumock/monitoringsuite"
)

// syncBuffer is a log sink the data plane writes while the test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// waitLogged waits for a log line holding every sub. The data plane logs a
// request after answering it, so the client may get ahead of the log.
func (b *syncBuffer) waitLogged(t *testing.T, subs ...string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		for line := range strings.Lines(b.String()) {
			ok := true
			for _, sub := range subs {
				ok = ok && strings.Contains(line, sub)
			}
			if ok {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no log line with %q: %s", subs, b.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestDataPlaneFault(t *testing.T) {
	rw := snappy.Encode(nil, encodeRemoteWrite("up", 1, 1700000000000))
	const dumpPrefix = "metrics-remotewrite-"

	// newServer starts a data plane with the given faults, returning its
	// remote-write URL, its dump directory and its log.
	newServer := func(t *testing.T, cfg monitoringsuite.Config) (url, dumpDir string, log *syncBuffer) {
		t.Helper()
		log = &syncBuffer{}
		cfg.EnableDataPlane = true
		cfg.DataPlaneAddr = "127.0.0.1:0"
		cfg.DataPlaneDumpDir = t.TempDir()
		s, err := cfg.NewServer(core.ServerOptions{Logger: slog.New(slog.NewJSONHandler(log, nil))})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		srv := s.(*monitoringsuite.Server)
		return "http://" + srv.DataPlaneAddr() + "/prometheus/api/v1/write", cfg.DataPlaneDumpDir, log
	}

	t.Run("before", func(t *testing.T) {
		url, dumpDir, log := newServer(t, monitoringsuite.Config{DataPlaneFault: []string{"503:1"}})
		resp, err := http.Post(url, "application/x-protobuf", bytes.NewReader(rw))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusServiceUnavailable)
		}
		if body, _ := io.ReadAll(resp.Body); !strings.Contains(string(body), "fault injection") {
			t.Errorf("body = %q, want a fault injection message", body)
		}
		if dumpContains(t, dumpDir, dumpPrefix) {
			t.Error("a before-phase fault must not ingest the payload")
		}
		log.waitLogged(t, `"msg":"data plane request"`, `"status":503`)
	})

	t.Run("after", func(t *testing.T) {
		url, dumpDir, _ := newServer(t, monitoringsuite.Config{DataPlaneFault: []string{"500:1:after"}})
		if code := post(t, url, "application/x-protobuf", rw); code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want %d", code, http.StatusInternalServerError)
		}
		if !dumpContains(t, dumpDir, dumpPrefix, "__name__", "up") {
			t.Error("an after-phase fault must ingest the payload")
		}
	})

	t.Run("reset", func(t *testing.T) {
		url, _, log := newServer(t, monitoringsuite.Config{DataPlaneFault: []string{"reset:1"}})
		resp, err := http.Post(url, "application/x-protobuf", bytes.NewReader(rw))
		if err == nil {
			resp.Body.Close()
			t.Fatalf("expected a transport error, got status %d", resp.StatusCode)
		}
		log.waitLogged(t, `"msg":"data plane request"`, `"status":499`)
	})

	t.Run("masks the rate limit", func(t *testing.T) {
		url, _, _ := newServer(t, monitoringsuite.Config{
			DataPlaneFault:     []string{"503:1"},
			DataPlaneRateLimit: 1,
		})
		for i := range 3 {
			if code := post(t, url, "application/x-protobuf", rw); code != http.StatusServiceUnavailable {
				t.Fatalf("request %d status = %d, want %d", i, code, http.StatusServiceUnavailable)
			}
		}
	})

	t.Run("control-plane fault does not apply", func(t *testing.T) {
		url, _, _ := newServer(t, monitoringsuite.Config{Fault: []string{"500:1"}})
		if code := post(t, url, "application/x-protobuf", rw); code != http.StatusNoContent {
			t.Fatalf("status = %d, want %d", code, http.StatusNoContent)
		}
	})

	t.Run("invalid spec", func(t *testing.T) {
		_, err := monitoringsuite.NewHandler(monitoringsuite.Config{
			EnableDataPlane: true,
			DataPlaneAddr:   "127.0.0.1:0",
			DataPlaneFault:  []string{"bogus"},
		})
		if err == nil {
			t.Fatal("expected an error for an invalid --data-plane-fault spec")
		}
	})
}
