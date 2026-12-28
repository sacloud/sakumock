package networkingsuite

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/sacloud/sakumock/core"
)

// Config holds the Networking Suite mock server's options.
type Config struct {
	Addr            string        `help:"Listen address" default:"127.0.0.1:18096" env:"NETWORKING_SUITE_LOCALSERVER_ADDR"`
	Latency         time.Duration `help:"Artificial latency added to every API response" env:"NETWORKING_SUITE_LATENCY"`
	RateLimit       float64       `help:"HTTP rate limit (events per --rate-limit-window, 0 disables)" default:"0" env:"NETWORKING_SUITE_RATE_LIMIT"`
	RateLimitWindow time.Duration `help:"Window for --rate-limit (e.g. 1s, 1m)" default:"1s" env:"NETWORKING_SUITE_RATE_LIMIT_WINDOW"`
	Fault           []string      `help:"Inject faults: CODE:RATE[:PHASE], repeatable — return HTTP status CODE (or drop the connection when CODE is 'reset') with probability RATE, before (default) or after running the handler" placeholder:"CODE:RATE[:PHASE]" env:"NETWORKING_SUITE_FAULT"`
	Debug           bool          `help:"Enable debug mode" env:"NETWORKING_SUITE_DEBUG" default:"false"`

	// idGen, when non-nil, is the resource ID generator injected by the unified
	// binary via NewServer; nil means the store creates its own.
	idGen *core.IDGenerator

	// logger, when non-nil, is the base logger injected by the unified binary
	// via NewServer; nil means the server falls back to slog.Default().
	logger *slog.Logger

	// stateDir, when non-empty, is the directory the store is persisted in
	// (--state-dir), set by cli.go or injected by the unified binary.
	stateDir string
}

// ClientEnv returns the environment variables a client (the SAKURA Cloud SDK or
// Terraform provider) sets to reach this mock. The Networking Suite API and
// its service endpoint gateway API are served on the same address, so it
// exposes both endpoint keys.
func (c Config) ClientEnv() []core.EnvVar {
	url := "http://" + c.Addr
	return []core.EnvVar{
		{Key: "SAKURA_ENDPOINTS_NETWORKING_SUITE", Value: url},
		{Key: "SAKURA_ENDPOINTS_NETWORKING_SUITE_SEG", Value: url},
	}
}

// Name returns the service's short name.
func (Config) Name() string { return "networking-suite" }

// Doc returns the service's embedded README.
func (Config) Doc() string { return Doc }

// ListenAddr returns the configured listen address.
func (c Config) ListenAddr() string { return c.Addr }

// NewServer builds the mock server with the shared options.
func (c Config) NewServer(opts core.ServerOptions) (core.Server, error) {
	c.idGen = opts.IDGen
	c.logger = opts.Logger
	c.stateDir = opts.StateDir
	return NewHandler(c)
}

var (
	_ core.Server        = (*Server)(nil)
	_ core.ServiceConfig = Config{}
)

// Server is the Networking Suite mock server. It is an http.Handler, so it can
// be mounted directly or started on a local listener with NewTestServer.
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
	// segRateLimiter, segFault and segValidator are the counterparts for the
	// service endpoint gateway API routes: the same settings and schemas, but
	// a rate-limit bucket of its own (it is a separate API) and errors written
	// as that API's problem details.
	segRateLimiter *core.RateLimiter
	segFault       *core.FaultInjector
	segValidator   *core.BodyValidator
	// validator rejects request bodies violating the spec-derived constraints
	// in the generated bodySchemas table (validate_gen.go).
	validator *core.BodyValidator
	// respValidator checks handler responses against the generated
	// responseSchemas table. Violations never alter the response: they are
	// logged at Warn and inspectable via GET /_sakumock/spec-violations.
	respValidator *core.ResponseValidator
	logger        *slog.Logger
}

// NewHandler builds the mock server as an http.Handler, without a listener.
func NewHandler(cfg Config) (*Server, error) {
	base := cfg.logger
	if base == nil {
		base = slog.Default()
	}
	logger := base.With("service", cfg.Name())
	fault, err := core.ParseFaultSpecs(cfg.Fault, core.WithFaultErrorWriter(writeError))
	if err != nil {
		return nil, err
	}
	segFault, err := core.ParseFaultSpecs(cfg.Fault, core.WithFaultErrorWriter(writeProblem))
	if err != nil {
		return nil, err
	}
	s := &Server{
		fault:    fault,
		segFault: segFault,
		segRateLimiter: core.NewRateLimiter(
			cfg.RateLimit,
			core.WithRateLimitWindow(cfg.RateLimitWindow),
			core.WithRateLimitErrorWriter(writeProblem),
		),
		segValidator: core.NewBodyValidator(bodySchemas, writeProblem),
		store:        NewStore(logger),
		latency:      cfg.Latency,
		logger:       logger,
		rateLimiter: core.NewRateLimiter(
			cfg.RateLimit,
			core.WithRateLimitWindow(cfg.RateLimitWindow),
			core.WithRateLimitErrorWriter(func(w http.ResponseWriter, status int, message string) {
				writeError(w, status, message)
			}),
		),
		validator:     core.NewBodyValidator(bodySchemas, writeError),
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
	return s, nil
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

// Close stops the test server, saves the state when --state-dir is set, and
// releases the store.
func (s *Server) Close() {
	if s.httpServer != nil {
		s.httpServer.Close()
	}
	if err := s.state.Save(); err != nil {
		s.logger.Error("failed to save state", "path", s.state.Path(), "error", err)
	}
	s.store.Close()
}
