package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sacloud/sakumock/core"
)

func newTestAllCmd() *AllCmd {
	c := &AllCmd{}
	c.Addr = "127.0.0.1:18000"
	c.Simplemq.Addr = "127.0.0.1:18080"
	c.Kms.Addr = "127.0.0.1:18081"
	c.Secretmanager.Addr = "127.0.0.1:18082"
	c.Simplenotification.Addr = "127.0.0.1:18083"
	c.Monitoringsuite.Addr = "127.0.0.1:18084"
	c.Eventbus.Addr = "127.0.0.1:18085"
	c.Objectstorage.Addr = "127.0.0.1:18086"
	c.Iam.Addr = "127.0.0.1:18087"
	c.Apprun.Addr = "127.0.0.1:18088"
	c.ApprunDedicated.Addr = "127.0.0.1:18089"
	c.Workflows.Addr = "127.0.0.1:18090"
	c.Apigw.Addr = "127.0.0.1:18091"
	c.Cloudhsm.Addr = "127.0.0.1:18092"
	c.Seg.Addr = "127.0.0.1:18093"
	c.Addon.Addr = "127.0.0.1:18094"
	c.SecurityControl.Addr = "127.0.0.1:18095"
	c.NetworkingSuite.Addr = "127.0.0.1:18096"
	c.Simpleai.Addr = "127.0.0.1:18097"
	c.DatabaseSuiteMysql.Addr = "127.0.0.1:18098"
	return c
}

func TestAllBuild(t *testing.T) {
	services, err := newTestAllCmd().build()
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	defer func() {
		for _, s := range services {
			s.server.Close()
		}
	}()

	if got, want := len(services), 19; got != want {
		t.Fatalf("got %d services, want %d", got, want)
	}
	if services[0].cfg.Name() != "simplemq" || len(services[0].cfg.ClientEnv()) != 2 {
		t.Errorf("simplemq should expose both control- and data-plane keys, got %+v", services[0])
	}
	// A server built without a listener (NewHandler via NewServer) has no test
	// URL; the contract is "" rather than a nil dereference.
	for _, s := range services {
		if got := s.server.TestURL(); got != "" {
			t.Errorf("%s: TestURL() = %q for a listener-less server, want \"\"", s.cfg.Name(), got)
		}
	}
}

func TestAllSharesOneIDGenerator(t *testing.T) {
	c := newTestAllCmd()
	services, err := c.build()
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	defer func() {
		for _, s := range services {
			s.server.Close()
		}
	}()

	byName := map[string]core.Server{}
	for _, s := range services {
		byName[s.cfg.Name()] = s.server
	}

	// Create one resource in two different services (both auth-free). With a
	// shared generator their IDs must differ; without it both would be the
	// same base value.
	vaultID := postResourceID(t, byName["secretmanager"], "/secretmanager/vaults",
		`{"Vault":{"Name":"v","KmsKeyID":"k"}}`, "Vault")
	// The simplenotification spec marks every CommonServiceItem field
	// required, and the generated validation enforces that.
	destID := postResourceID(t, byName["simplenotification"], "/commonserviceitem",
		`{"CommonServiceItem":{"Name":"d","Description":"","Icon":null,"Tags":[],"ServiceClass":"cloud/saknoticedestination/2","Provider":{"Class":"saknoticedestination"},"Settings":{}}}`, "CommonServiceItem")

	if vaultID == "" || destID == "" {
		t.Fatalf("missing IDs: vault=%q dest=%q", vaultID, destID)
	}
	if vaultID == destID {
		t.Errorf("services minted the same ID %q; under `all` they should share one generator and differ", vaultID)
	}
}

func postResourceID(t *testing.T, h core.Server, path, body, wrapper string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST %s: status %d, body %s", path, rec.Code, rec.Body.String())
	}
	var wrapped map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &wrapped); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	var item struct {
		ID string `json:"ID"`
	}
	if err := json.Unmarshal(wrapped[wrapper], &item); err != nil {
		t.Fatalf("decode %s.%s: %v", path, wrapper, err)
	}
	return item.ID
}

func envLines(vars []core.EnvVar) []string {
	lines := make([]string, len(vars))
	for i, v := range vars {
		lines[i] = v.Key + "=" + v.Value
	}
	return lines
}

func TestAllMountHandler(t *testing.T) {
	instances, err := newTestAllCmd().build()
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	defer func() {
		for _, i := range instances {
			i.server.Close()
		}
	}()
	h := mountHandler(instances)

	for _, i := range instances {
		for _, p := range []string{"/_sakumock/spec-violations", core.HealthPath} {
			path := core.MountPath(i.cfg.Name()) + p
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Errorf("GET %s: status %d, want 200", path, rec.Code)
			}
		}
	}

	// The root health endpoint lists every mounted service.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, core.HealthPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d, want 200", core.HealthPath, rec.Code)
	}
	var health core.HealthStatus
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil {
		t.Fatal(err)
	}
	if health.Status != "ok" || len(health.Services) != len(instances) {
		t.Errorf("GET %s: got %+v, want status ok with %d services", core.HealthPath, health, len(instances))
	}

	// Without a mount path nothing matches: paths collide across services.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/_sakumock/spec-violations", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET without mount path: status %d, want 404", rec.Code)
	}
}

func TestAllServiceLinkEnv(t *testing.T) {
	tests := []struct {
		name            string
		perServicePorts bool
		want            string
	}{
		{"mounted", false, "http://0.0.0.0:18000/simplemq"},
		{"per-service ports", true, "http://0.0.0.0:18080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestAllCmd()
			c.PerServicePorts = tt.perServicePorts
			c.ListenHost = "0.0.0.0"
			got := map[string]string{}
			for _, e := range c.serviceLinkEnv() {
				got[e.Key] = e.Value
			}
			if v := got["SAKURA_ENDPOINTS_SIMPLE_MQ_QUEUE"]; v != tt.want {
				t.Errorf("SAKURA_ENDPOINTS_SIMPLE_MQ_QUEUE = %q, want %q", v, tt.want)
			}
		})
	}
}

// --state-dir reaches the services through core.ServerOptions: a resource
// created in one run is still there in the next.
func TestAllStateDir(t *testing.T) {
	dir := t.TempDir()
	run := func(do func(h http.Handler)) {
		t.Helper()
		c := newTestAllCmd()
		c.StateDir = dir
		services, err := c.build()
		if err != nil {
			t.Fatalf("build: %v", err)
		}
		defer func() {
			for _, s := range services {
				s.server.Close()
			}
		}()
		do(mountHandler(services))
	}

	run(func(h http.Handler) {
		req := httptest.NewRequest(http.MethodPost, "/kms/kms/keys", strings.NewReader(`{"Key":{"Name":"persisted","KeyOrigin":"generated"}}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create key: %d %s", rec.Code, rec.Body)
		}
	})
	if _, err := os.Stat(filepath.Join(dir, "kms.json")); err != nil {
		t.Fatalf("kms state file: %v", err)
	}
	run(func(h http.Handler) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/kms/kms/keys", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"persisted"`) {
			t.Errorf("list keys after restart: %d %s", rec.Code, rec.Body)
		}
	})
}

// `sakumock all --profile-dir` writes the profile `sakumock env --profile-dir`
// writes for the same flags, so the client needs no second command.
func TestAllProfileDir(t *testing.T) {
	tests := []struct {
		name string
		auto bool
	}{
		{"plain", false},
		{"tls-auto", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			read := func(dir string) string {
				t.Helper()
				data, err := os.ReadFile(filepath.Join(dir, core.ClientProfileName, "config.json"))
				if err != nil {
					t.Fatal(err)
				}
				// The CA is under each command's own directory: compare its
				// path relative to that (the JSON escapes Windows paths, so
				// the directory cannot be replaced in the text).
				var profile map[string]any
				if err := json.Unmarshal(data, &profile); err != nil {
					t.Fatal(err)
				}
				if ca, ok := profile["CACertPEMPath"].(string); ok {
					rel, err := filepath.Rel(dir, ca)
					if err != nil {
						t.Fatal(err)
					}
					profile["CACertPEMPath"] = filepath.ToSlash(rel)
				}
				out, err := json.MarshalIndent(profile, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				return string(out)
			}

			all := newTestAllCmd()
			all.ProfileDir = t.TempDir()
			all.TLSAuto.Auto = tt.auto
			all.TLSAuto = all.TLSAuto.WithProfileDir(all.ProfileDir)
			if err := all.writeProfile(); err != nil {
				t.Fatalf("writeProfile: %v", err)
			}

			env := newTestEnvCmd()
			env.ProfileDir = t.TempDir()
			env.TLSAuto.Auto = tt.auto
			env.Output = filepath.Join(t.TempDir(), "sakumock.env")
			if err := env.Run(t.Context()); err != nil {
				t.Fatalf("env: %v", err)
			}

			got, want := read(all.ProfileDir), read(env.ProfileDir)
			if got != want {
				t.Errorf("profile of all:\n%s\nprofile of env:\n%s", got, want)
			}
			if scheme := map[bool]string{false: `"http://`, true: `"https://`}[tt.auto]; !strings.Contains(got, scheme) {
				t.Errorf("profile endpoints are not %s...\n%s", scheme, got)
			}
			if tt.auto != strings.Contains(got, `"CACertPEMPath": "tls/ca.pem"`) {
				t.Errorf("CACertPEMPath tls/ca.pem in the profile = %v, want %v\n%s", !tt.auto, tt.auto, got)
			}
		})
	}
}

func TestAllNoProfileDir(t *testing.T) {
	if err := newTestAllCmd().writeProfile(); err != nil {
		t.Errorf("writeProfile without --profile-dir: %v", err)
	}
}
