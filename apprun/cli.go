package apprun

import (
	"context"
	"io"
	"log/slog"
	"os"

	"github.com/sacloud/sakumock"
	"github.com/sacloud/sakumock/core"
)

// Command is the CLI command for the AppRun mock server. It embeds Config so the
// same struct works both as a standalone binary (flat flags) and as a
// subcommand of the unified sakumock binary.
type Command struct {
	Config
	TLS      core.TLSFiles `embed:"" prefix:"tls-" envprefix:"APPRUN_TLS_"`
	StateDir string        `help:"Directory to persist applications, versions, traffic and packet filters in (apprun.json), so they survive a restart; empty keeps them in memory only" placeholder:"DIR" env:"APPRUN_STATE_DIR"`
	Routes   bool          `help:"List supported HTTP routes and exit"`
	Docs     bool          `help:"Print this service's documentation (README) and exit"`
}

// Run starts the mock server and serves until ctx is canceled, or prints the
// route table (--routes) or the documentation (--docs) and returns.
func (c *Command) Run(ctx context.Context) error {
	if c.Docs {
		_, err := io.WriteString(os.Stdout, Doc)
		return err
	}

	if c.Routes {
		h, err := NewHandler(Config{})
		if err != nil {
			return err
		}
		defer h.Close()
		return core.PrintRoutes(os.Stdout, h.Routes())
	}

	if err := c.TLS.Validate(); err != nil {
		return err
	}

	core.SetupLogger(c.Debug)

	shutdownTracing, err := core.SetupTracing(ctx)
	if err != nil {
		return err
	}
	defer shutdownTracing()

	c.Config.tls = c.TLS
	c.Config.stateDir = c.StateDir
	h, err := NewHandler(c.Config)
	if err != nil {
		return err
	}
	defer h.Close()

	slog.Info("sakumock-apprun starting",
		"version", sakumock.Version,
		"addr", c.Addr,
		"latency", c.Latency,
		"rate_limit", core.RateLimitHint(c.RateLimit, c.RateLimitWindow, ""),
		"fault", core.FaultHint(c.Fault),
		"data_plane", c.EnableDataPlane,
		"state_dir", c.StateDir,
		"debug", c.Debug,
	)
	if c.EnableDataPlane {
		slog.Info("data plane listening", "addr", h.DataPlaneAddr(), "latency", c.DataPlaneLatency,
			"rate_limit", core.RateLimitHint(c.DataPlaneRateLimit, c.DataPlaneRateLimitWindow, ""),
			"fault", core.FaultHint(c.DataPlaneFault))
	}
	slog.Info("to use with sacloud-sdk-go",
		core.LogArgs(core.WithTLSScheme(append(c.ClientEnv(), core.DummyCredentialEnv()...), c.TLS.Enabled()))...)
	return core.Serve(ctx, c.Addr, core.TraceHandler(c.Name(), h), c.TLS)
}
