package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"sync"

	"github.com/sacloud/sakumock"
	"github.com/sacloud/sakumock/addon"
	"github.com/sacloud/sakumock/apigw"
	"github.com/sacloud/sakumock/apprun"
	"github.com/sacloud/sakumock/apprundedicated"
	"github.com/sacloud/sakumock/cloudhsm"
	"github.com/sacloud/sakumock/core"
	"github.com/sacloud/sakumock/databasesuitemysql"
	"github.com/sacloud/sakumock/eventbus"
	"github.com/sacloud/sakumock/iam"
	"github.com/sacloud/sakumock/kms"
	"github.com/sacloud/sakumock/monitoringsuite"
	"github.com/sacloud/sakumock/networkingsuite"
	"github.com/sacloud/sakumock/objectstorage"
	"github.com/sacloud/sakumock/secretmanager"
	"github.com/sacloud/sakumock/securitycontrol"
	"github.com/sacloud/sakumock/seg"
	"github.com/sacloud/sakumock/simpleai"
	"github.com/sacloud/sakumock/simplemq"
	"github.com/sacloud/sakumock/simplenotification"
	"github.com/sacloud/sakumock/workflows"
)

// serviceConfigs embeds every service's Config with its CLI prefix. It is
// shared by the commands that operate on the whole suite (`all`, `env`), so
// they expose the same per-service flags and iterate the same set of services,
// and passing the same flags to both makes the emitted endpoints match.
//
// Registering a new service here — as a field below and an entry in configs() —
// is all that is needed to add it to those commands; name, address, endpoint
// vars, and construction all come through the core.ServiceConfig interface.
type serviceConfigs struct {
	Simplemq           simplemq.Config           `embed:"" prefix:"simplemq-"`
	Kms                kms.Config                `embed:"" prefix:"kms-"`
	Secretmanager      secretmanager.Config      `embed:"" prefix:"secretmanager-"`
	Simplenotification simplenotification.Config `embed:"" prefix:"simplenotification-"`
	Monitoringsuite    monitoringsuite.Config    `embed:"" prefix:"monitoringsuite-"`
	Eventbus           eventbus.Config           `embed:"" prefix:"eventbus-"`
	Objectstorage      objectstorage.Config      `embed:"" prefix:"objectstorage-"`
	Iam                iam.Config                `embed:"" prefix:"iam-"`
	Apprun             apprun.Config             `embed:"" prefix:"apprun-"`
	ApprunDedicated    apprundedicated.Config    `embed:"" prefix:"apprun-dedicated-"`
	Workflows          workflows.Config          `embed:"" prefix:"workflows-"`
	Apigw              apigw.Config              `embed:"" prefix:"apigw-"`
	Cloudhsm           cloudhsm.Config           `embed:"" prefix:"cloudhsm-"`
	Seg                seg.Config                `embed:"" prefix:"seg-"`
	Addon              addon.Config              `embed:"" prefix:"addon-"`
	SecurityControl    securitycontrol.Config    `embed:"" prefix:"security-control-"`
	NetworkingSuite    networkingsuite.Config    `embed:"" prefix:"networking-suite-"`
	Simpleai           simpleai.Config           `embed:"" prefix:"simpleai-"`
	DatabaseSuiteMysql databasesuitemysql.Config `embed:"" prefix:"database-suite-mysql-"`

	// TLS is one common certificate/key pair applied to every service's listeners
	// (control plane and data plane). When both files are set, all listeners serve
	// HTTPS; otherwise plain HTTP. It is a single suite-wide option, not per
	// service, because every listener runs on the same host (only the port differs).
	TLS core.TLSFiles `embed:"" prefix:"tls-" envprefix:"SAKUMOCK_TLS_"`

	// TLSAuto generates that pair, signed by a CA clients are told to trust.
	TLSAuto core.TLSAuto `embed:"" prefix:"tls-" envprefix:"SAKUMOCK_TLS_"`

	// Addr is the one listener every control plane shares, each mounted under
	// core.MountPath. PerServicePorts switches to a listener per service on its
	// --<service>-addr instead. Data planes keep their own listeners either way.
	Addr            string `name:"addr" placeholder:"ADDR" default:"127.0.0.1:18000" env:"SAKUMOCK_ADDR" help:"Listen address shared by every service's control plane, each under /<service> (e.g. /kms)"`
	PerServicePorts bool   `name:"per-service-ports" env:"SAKUMOCK_PER_SERVICE_PORTS" help:"Deprecated (use the single --addr listener): serve each service's control plane on its own --<service>-addr instead of under --addr"`
}

// tlsEnabled reports whether the listeners serve HTTPS, with a given or a
// generated certificate.
func (c *serviceConfigs) tlsEnabled() bool {
	return c.TLS.Enabled() || c.TLSAuto.Auto
}

// validateTLS rejects a half-configured or contradictory TLS setup.
func (c *serviceConfigs) validateTLS() error {
	if err := c.TLS.Validate(); err != nil {
		return err
	}
	return c.TLSAuto.Validate(c.TLS)
}

func (c *serviceConfigs) configs() []core.ServiceConfig {
	return []core.ServiceConfig{c.Simplemq, c.Kms, c.Secretmanager, c.Simplenotification, c.Monitoringsuite, c.Eventbus, c.Objectstorage, c.Iam, c.Apprun, c.ApprunDedicated, c.Workflows, c.Apigw, c.Cloudhsm, c.Seg, c.Addon, c.SecurityControl, c.NetworkingSuite, c.Simpleai, c.DatabaseSuiteMysql}
}

// AllCmd runs every mock service together in a single process, all control
// planes on one listener (--addr) unless --per-service-ports is set.
// Per-service flags remain available with a service prefix (e.g. --kms-latency),
// so the defaults match the standalone subcommands.
type AllCmd struct {
	serviceConfigs

	Config            configFileFlag `name:"config" placeholder:"PATH" help:"Load service options from a YAML or JSON file, nested per service (e.g. 'kms: {latency: 5s}'); CLI flags override it"`
	Debug             bool           `help:"Enable debug logging for all services"`
	ListenHost        string         `name:"listen-host" placeholder:"HOST" help:"Bind every service to this host instead of each service's configured address (e.g. 0.0.0.0 to accept connections from outside a container). The port is kept."`
	ProfileDir        string         `name:"profile-dir" type:"path" placeholder:"DIR" help:"Write the endpoints and dummy credentials as an SDK profile under this directory (DIR/sakumock/config.json) at startup, as 'sakumock env --profile-dir' does. With --tls-auto the generated CA is kept in its tls subdirectory unless --tls-ca-dir is set."`
	StateDir          string         `name:"state-dir" placeholder:"DIR" env:"SAKUMOCK_STATE_DIR" help:"Directory to persist every service's state in (one file per service), so resources survive a restart; empty keeps state in memory only"`
	EnableServiceLink bool           `name:"enable-service-link" help:"Enable cross-service forwarding over HTTP (e.g. EventBus fires to SimpleMQ)" env:"SAKUMOCK_ENABLE_SERVICE_LINK" default:"false"`
}

type serviceInstance struct {
	cfg    core.ServiceConfig
	server core.Server
}

func (c *AllCmd) bindAddr(listenAddr string) string {
	if c.ListenHost == "" {
		return listenAddr
	}
	_, port, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return listenAddr
	}
	return net.JoinHostPort(c.ListenHost, port)
}

// listenHosts returns the hosts the control planes are reached at, for the
// generated certificate to cover: --listen-host and the host of every
// configured listen address.
func (c *AllCmd) listenHosts() []string {
	hosts := []string{c.ListenHost}
	addrs := []string{c.Addr}
	for _, cfg := range c.configs() {
		addrs = append(addrs, cfg.ListenAddr())
	}
	for _, addr := range addrs {
		if host, _, err := net.SplitHostPort(addr); err == nil {
			hosts = append(hosts, host)
		}
	}
	return hosts
}

// serviceLinkEnv collects every service's ClientEnv (with --listen-host and
// TLS scheme applied) plus dummy credentials into one slice. Services that
// support cross-service forwarding pass these to saclient.Client.SetEnviron
// to configure SDK clients, so they never hard-code another service's
// endpoint env var name.
func (c *AllCmd) serviceLinkEnv() []core.EnvVar {
	var vars []core.EnvVar
	for _, cfg := range c.configs() {
		if !c.PerServicePorts {
			env, err := core.MountedClientEnv(cfg, c.bindAddr(c.Addr))
			if err != nil {
				slog.Warn("service link env", "service", cfg.Name(), "error", err)
				continue
			}
			vars = append(vars, env...)
			continue
		}
		for _, e := range cfg.ClientEnv() {
			if c.ListenHost != "" {
				if u, err := url.Parse(e.Value); err == nil {
					_, port, splitErr := net.SplitHostPort(cfg.ListenAddr())
					if splitErr == nil {
						u.Host = net.JoinHostPort(c.ListenHost, port)
						e.Value = u.String()
					}
				}
			}
			vars = append(vars, e)
		}
	}
	vars = core.WithTLSScheme(vars, c.tlsEnabled())
	vars = append(vars, core.DummyCredentialEnv()...)
	// The forwarding SDK clients must trust the generated CA as well.
	vars = append(vars, c.TLSAuto.ClientEnv()...)
	return vars
}

// build constructs every service's server. On error it closes the servers it
// already created so no store is leaked.
func (c *AllCmd) build() ([]serviceInstance, error) {
	opts := core.ServerOptions{
		IDGen:    core.NewIDGenerator(core.DefaultIDBase()),
		Logger:   slog.Default(),
		TLS:      c.TLS,
		StateDir: c.StateDir,
	}
	if c.EnableServiceLink {
		opts.ServiceLinkEnv = c.serviceLinkEnv()
	}

	var instances []serviceInstance
	for _, cfg := range c.configs() {
		srv, err := cfg.NewServer(opts)
		if err != nil {
			for _, i := range instances {
				i.server.Close()
			}
			return nil, fmt.Errorf("%s: %w", cfg.Name(), err)
		}
		instances = append(instances, serviceInstance{cfg: cfg, server: srv})
	}
	return instances, nil
}

func (c *AllCmd) debug() bool {
	return c.Debug || c.Simplemq.Debug || c.Kms.Debug || c.Secretmanager.Debug || c.Simplenotification.Debug || c.Monitoringsuite.Debug || c.Eventbus.Debug || c.Objectstorage.Debug || c.Iam.Debug || c.Apprun.Debug || c.ApprunDedicated.Debug || c.Workflows.Debug || c.Apigw.Debug || c.Cloudhsm.Debug || c.Seg.Debug || c.Addon.Debug || c.SecurityControl.Debug || c.NetworkingSuite.Debug || c.Simpleai.Debug || c.DatabaseSuiteMysql.Debug
}

// Run starts every mock service and serves until ctx is canceled. If one
// service fails (e.g. its port is in use), the rest are shut down too.
func (c *AllCmd) Run(ctx context.Context) error {
	c.TLSAuto = c.TLSAuto.WithProfileDir(c.ProfileDir)
	if err := c.validateTLS(); err != nil {
		return err
	}
	core.SetupLogger(c.debug())

	if c.TLSAuto.Auto {
		// The CA certificate is in place before any listener starts, so a
		// healthy sakumock implies clients can read it.
		files, cleanup, err := c.TLSAuto.Generate(c.listenHosts()...)
		if err != nil {
			return fmt.Errorf("generate TLS certificate: %w", err)
		}
		defer cleanup()
		c.TLS = files
		slog.Info("generated TLS certificate", "ca_cert", c.TLSAuto.CACertPath())
	}

	shutdownTracing, err := core.SetupTracing(ctx)
	if err != nil {
		return err
	}
	defer shutdownTracing()

	instances, err := c.build()
	if err != nil {
		return err
	}
	defer func() {
		for _, i := range instances {
			i.server.Close()
		}
	}()

	if err := c.writeProfile(); err != nil {
		return err
	}

	slog.Info("sakumock all starting", "version", sakumock.Version, "service_link", c.EnableServiceLink, "state_dir", c.StateDir)
	if !c.PerServicePorts {
		return c.serveMounted(ctx, instances)
	}
	for _, i := range instances {
		slog.Info("starting service", "service", i.cfg.Name(), "addr", c.bindAddr(i.cfg.ListenAddr()), "scheme", c.TLS.Scheme())
	}
	slog.Info("run `sakumock env` to emit a dotenv file (endpoints + dummy credentials) for your SDK / Terraform client")

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	errs := make([]error, len(instances))
	for idx, inst := range instances {
		wg.Add(1)
		go func(idx int, inst serviceInstance) {
			defer wg.Done()
			// If any service stops (clean shutdown or bind error), cancel the
			// shared context so the others stop as well.
			defer cancel()
			if err := core.Serve(ctx, c.bindAddr(inst.cfg.ListenAddr()), core.TraceHandler(inst.cfg.Name(), inst.server), c.TLS); err != nil {
				errs[idx] = fmt.Errorf("%s: %w", inst.cfg.Name(), err)
			}
		}(idx, inst)
	}
	wg.Wait()

	return errors.Join(errs...)
}

// writeProfile writes the SDK profile of --profile-dir, the one `sakumock env
// --profile-dir` writes for the same flags, and logs what selects it. It is in
// place before any listener starts, so a healthy sakumock implies a client can
// load it.
func (c *AllCmd) writeProfile() error {
	if c.ProfileDir == "" {
		return nil
	}
	vars, err := c.clientEnv("")
	if err != nil {
		return err
	}
	env, err := core.WriteClientProfile(c.ProfileDir, vars)
	if err != nil {
		return fmt.Errorf("write SDK profile: %w", err)
	}
	slog.Info("wrote SDK profile; set these in your SDK / Terraform client", core.LogArgs(env)...)
	return nil
}

// serveMounted serves every control plane on c.Addr, each under its
// core.MountPath.
func (c *AllCmd) serveMounted(ctx context.Context, instances []serviceInstance) error {
	addr := c.bindAddr(c.Addr)
	for _, i := range instances {
		slog.Info("starting service", "service", i.cfg.Name(), "addr", addr, "path", core.MountPath(i.cfg.Name()), "scheme", c.TLS.Scheme())
	}
	slog.Info("run `sakumock env` to emit a dotenv file (endpoints + dummy credentials) for your SDK / Terraform client")
	return core.Serve(ctx, addr, mountHandler(instances), c.TLS)
}

func mountHandler(instances []serviceInstance) http.Handler {
	handlers := make([]core.MountedHandler, 0, len(instances))
	for _, i := range instances {
		handlers = append(handlers, core.MountedHandler{
			Name:    i.cfg.Name(),
			Handler: core.TraceHandler(i.cfg.Name(), i.server),
		})
	}
	return core.NewMountHandler(handlers)
}
