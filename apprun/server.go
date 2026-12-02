package apprun

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/sacloud/sakumock/core"
)

// Config holds the AppRun mock server's options.
type Config struct {
	Addr            string        `help:"Listen address" default:"127.0.0.1:18088" env:"APPRUN_LOCALSERVER_ADDR"`
	Latency         time.Duration `help:"Artificial latency added to every control-plane API response" env:"APPRUN_LATENCY"`
	RateLimit       float64       `help:"HTTP rate limit (events per --rate-limit-window, 0 disables)" default:"0" env:"APPRUN_RATE_LIMIT"`
	RateLimitWindow time.Duration `help:"Window for --rate-limit (e.g. 1s, 1m)" default:"1s" env:"APPRUN_RATE_LIMIT_WINDOW"`
	Fault           []string      `help:"Inject faults: CODE:RATE[:PHASE], repeatable — return HTTP status CODE (or drop the connection when CODE is 'reset') with probability RATE, before (default) or after running the handler" placeholder:"CODE:RATE[:PHASE]" env:"APPRUN_FAULT"`
	Debug           bool          `help:"Enable debug mode" env:"APPRUN_DEBUG" default:"false"`

	EnableDataPlane          bool          `help:"Enable data plane (reverse proxy to Docker containers)" env:"APPRUN_ENABLE_DATA_PLANE" default:"false"`
	DataPlaneAddr            string        `help:"Data plane address (control-plane port + 10000)" env:"APPRUN_DATA_PLANE_ADDR" default:"127.0.0.1:28088"`
	DataPlaneLatency         time.Duration `help:"Artificial latency added to every data plane response" env:"APPRUN_DATA_PLANE_LATENCY"`
	DataPlaneRateLimit       float64       `help:"Data plane HTTP rate limit, shared across all its requests (events per --data-plane-rate-limit-window, 0 disables)" default:"0" env:"APPRUN_DATA_PLANE_RATE_LIMIT"`
	DataPlaneRateLimitWindow time.Duration `help:"Window for --data-plane-rate-limit (e.g. 1s, 1m)" default:"1s" env:"APPRUN_DATA_PLANE_RATE_LIMIT_WINDOW"`
	DataPlaneFault           []string      `help:"Inject faults into the data plane: CODE:RATE[:PHASE], repeatable — return HTTP status CODE (or drop the connection when CODE is 'reset') with probability RATE, before (default) or after running the handler" placeholder:"CODE:RATE[:PHASE]" env:"APPRUN_DATA_PLANE_FAULT"`

	idGen  *core.IDGenerator
	logger *slog.Logger
	tls    core.TLSFiles

	// stateDir, when non-empty, is the directory the store is persisted in
	// (--state-dir), set by cli.go or injected by the unified binary.
	stateDir string
}

// ClientEnv returns the environment variables a client (the SAKURA Cloud SDK or
// Terraform provider) sets to reach this mock.
func (c Config) ClientEnv() []core.EnvVar {
	return []core.EnvVar{
		{Key: "SAKURA_ENDPOINTS_APPRUN_SHARED", Value: "http://" + c.Addr},
	}
}

// Name returns the service's short name.
func (Config) Name() string { return "apprun" }
func (Config) Doc() string  { return Doc }

// ListenAddr returns the configured listen address.
func (c Config) ListenAddr() string { return c.Addr }

// NewServer builds the mock server with the shared options.
func (c Config) NewServer(opts core.ServerOptions) (core.Server, error) {
	c.idGen = opts.IDGen
	c.logger = opts.Logger
	c.tls = opts.TLS
	c.stateDir = opts.StateDir
	return NewHandler(c)
}

var (
	_ core.Server        = (*Server)(nil)
	_ core.ServiceConfig = Config{}
)

// Server is the AppRun mock server. It is an http.Handler, so it can be mounted
// directly or started on a local listener with NewTestServer.
type Server struct {
	httpServer *httptest.Server
	mux        *http.ServeMux
	store      *MemoryStore
	// state saves the store to --state-dir after every request that may have
	// changed it; nil when persistence is not configured.
	state       *core.StateFile
	latency     time.Duration
	rateLimiter *core.RateLimiter
	fault       *core.FaultInjector
	// validator rejects request bodies violating the spec-derived constraints
	// in the generated bodySchemas table (validate_gen.go).
	validator *core.BodyValidator
	// respValidator checks handler responses against the generated
	// responseSchemas table. Violations never alter the response: they are
	// logged at Warn and inspectable via GET /_sakumock/spec-violations.
	respValidator *core.ResponseValidator
	logger        *slog.Logger
	docker        *DockerManager
	dp            *dataPlane
}

// NewHandler builds the mock server as an http.Handler, without a listener.
func NewHandler(cfg Config) (*Server, error) {
	base := cfg.logger
	if base == nil {
		base = slog.Default()
	}
	logger := base.With("service", cfg.Name())

	dataPlaneAddr := cfg.DataPlaneAddr
	publicURLFunc := func(appID string) string {
		host, port, err := net.SplitHostPort(dataPlaneAddr)
		if err != nil {
			return fmt.Sprintf("http://%s.localhost:28088", appID)
		}
		_ = host
		return fmt.Sprintf("http://%s.localhost:%s", appID, port)
	}

	fault, err := core.ParseFaultSpecs(cfg.Fault, core.WithFaultErrorWriter(writeAppError))
	if err != nil {
		return nil, err
	}
	s := &Server{
		fault:   fault,
		store:   NewStore(publicURLFunc),
		latency: cfg.Latency,
		logger:  logger,
		rateLimiter: core.NewRateLimiter(
			cfg.RateLimit,
			core.WithRateLimitWindow(cfg.RateLimitWindow),
			core.WithRateLimitErrorWriter(func(w http.ResponseWriter, status int, message string) {
				writeAppError(w, status, message)
			}),
		),
		validator:     core.NewBodyValidator(bodySchemas, writeAppError),
		respValidator: core.NewResponseValidator(responseSchemas, logger),
	}
	if cfg.idGen != nil {
		s.store.ids = cfg.idGen
	}
	s.state, err = core.OpenState(cfg.stateDir, cfg.Name(), s.store, logger)
	if err != nil {
		return nil, err
	}
	s.mux = s.buildMux()

	if cfg.EnableDataPlane {
		s.docker = NewDockerManager(logger, s.store)
		dp, err := startDataPlane(cfg, s.docker, s.store, logger)
		if err != nil {
			// Stop the monitor goroutine the manager has started.
			s.docker.Close()
			return nil, err
		}
		s.dp = dp
		s.restoreContainers()
	}

	return s, nil
}

func (s *Server) buildMux() *http.ServeMux {
	mux := http.NewServeMux()
	for _, rr := range s.routeTable() {
		mux.HandleFunc(rr.Route.Method+" "+rr.Route.Path, rr.Handler)
	}
	return mux
}

// NewTestServer builds the mock server and starts it on a local httptest
// listener. It panics if the server cannot be built.
func NewTestServer(cfg Config) *Server {
	s, err := NewHandler(cfg)
	if err != nil {
		panic(err)
	}
	s.httpServer = httptest.NewServer(s)
	return s
}

// TestURL is the base URL of a server started by NewTestServer, or "" when the
// server was built with NewHandler.
func (s *Server) TestURL() string {
	if s.httpServer == nil {
		return ""
	}
	return s.httpServer.URL
}

// SpecViolations returns the OpenAPI spec violations recorded so far by the
// response validator (also served at GET /_sakumock/spec-violations).
func (s *Server) SpecViolations() []core.SpecViolation {
	return s.respValidator.Violations()
}

// DataPlaneAddr is the data plane's listen address, or "" when it is disabled.
func (s *Server) DataPlaneAddr() string {
	if s.dp == nil {
		return ""
	}
	return s.dp.Addr()
}

// Close stops the test server and the data plane (removing its containers),
// saves the state when --state-dir is set, and releases the store.
func (s *Server) Close() {
	if s.httpServer != nil {
		s.httpServer.Close()
	}
	if err := s.state.Save(); err != nil {
		s.logger.Error("failed to save state", "path", s.state.Path(), "error", err)
	}
	if s.dp != nil {
		s.dp.Close()
	}
	s.store.Close()
}
