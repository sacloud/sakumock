//go:build terraform

package terraform

import (
	"bufio"
	"bytes"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestTerraformEndToEnd drives the fixture against `sakumock all` in its
// default mode, every control plane on one listener. It runs on a dynamically
// allocated free port rather than the fixed default, so the test never collides
// with — or accidentally talks to — a process already listening there.
func TestTerraformEndToEnd(t *testing.T) {
	addr := freeAddrs(t, 1)[0]
	runEndToEnd(t, []string{"--addr", addr}, []string{addr})
}

// TestTerraformEndToEndPerServicePorts drives the same fixture against
// `sakumock all --per-service-ports`, each service on its own free port passed
// via its prefixed --<service>-addr flag.
func TestTerraformEndToEndPerServicePorts(t *testing.T) {
	addrs := freeAddrs(t, 19)
	flags := []string{
		"--per-service-ports",
		"--simplemq-addr", addrs[0],
		"--kms-addr", addrs[1],
		"--secretmanager-addr", addrs[2],
		"--simplenotification-addr", addrs[3],
		"--monitoringsuite-addr", addrs[4],
		"--eventbus-addr", addrs[5],
		"--objectstorage-addr", addrs[6],
		"--iam-addr", addrs[7],
		"--apprun-addr", addrs[8],
		"--apprun-dedicated-addr", addrs[9],
		"--workflows-addr", addrs[10],
		"--apigw-addr", addrs[11],
		"--cloudhsm-addr", addrs[12],
		"--seg-addr", addrs[13],
		"--addon-addr", addrs[14],
		"--security-control-addr", addrs[15],
		"--networking-suite-addr", addrs[16],
		"--simpleai-addr", addrs[17],
		"--database-suite-mysql-addr", addrs[18],
	}
	runEndToEnd(t, flags, addrs)
}

// runEndToEnd builds sakumock, starts `sakumock all` with flags (also passed to
// `sakumock env`), waits for waitAddrs, and drives terraform apply → plan →
// destroy against it.
func runEndToEnd(t *testing.T, flags, waitAddrs []string) {
	t.Helper()
	tfBin, err := exec.LookPath("terraform")
	if err != nil {
		t.Skip("terraform binary not found in PATH; skipping end-to-end test")
	}

	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	// Build the unified binary from current source (go.work picks up local changes).
	binDir := t.TempDir()
	sakumockBin := filepath.Join(binDir, "sakumock")
	build := exec.Command("go", "build", "-o", sakumockBin, "./cmd/sakumock")
	build.Dir = repoRoot
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		t.Fatalf("build sakumock: %v", err)
	}

	// Write the client dotenv with the `env` subcommand (no server needed); given
	// the same flags, the endpoints point at the addresses `all` listens on below.
	envFile := filepath.Join(binDir, "sakumock.env")
	genEnv := exec.Command(sakumockBin, append([]string{"env", "--output", envFile}, flags...)...)
	genEnv.Stdout, genEnv.Stderr = os.Stdout, os.Stderr
	if err := genEnv.Run(); err != nil {
		t.Fatalf("sakumock env: %v", err)
	}

	srv := exec.Command(sakumockBin, append([]string{"all"}, flags...)...)
	srv.Stdout, srv.Stderr = os.Stdout, os.Stderr
	if err := srv.Start(); err != nil {
		t.Fatalf("start sakumock all: %v", err)
	}
	t.Cleanup(func() { stopProcess(srv) })

	for _, addr := range waitAddrs {
		waitPort(t, addr)
	}

	// Child env: drop any real SAKURA_* from the environment, then load the
	// dotenv the mock wrote (endpoints + dummy credentials) and set the zone.
	env := make([]string, 0, len(os.Environ()))
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "SAKURA_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, readEnvFile(t, envFile)...)
	env = append(env, "SAKURA_ZONE=tk1v") // tk1v is SAKURA Cloud's sandbox zone

	// Terraform runs in staged copies of the fixture so files can be left
	// out (knownSDKGaps) and no state lands in the source tree; the plugin
	// cache spares re-downloading the provider for every copy.
	fixture := filepath.Join(repoRoot, "test", "terraform")
	pluginCache := filepath.Join(t.TempDir(), "plugins")
	if err := os.MkdirAll(pluginCache, 0o755); err != nil {
		t.Fatal(err)
	}
	env = append(env, "TF_PLUGIN_CACHE_DIR="+pluginCache)

	mainDir := stageFixture(t, fixture, func(name string) bool {
		_, gap := knownSDKGaps[name]
		return !gap
	})
	applyPlanDestroy(t, tfBin, mainDir, env)

	for _, name := range slices.Sorted(maps.Keys(knownSDKGaps)) {
		dir := stageFixture(t, fixture, func(n string) bool {
			return filepath.Ext(n) != ".tf" || n == "main.tf" || n == name
		})
		expectSDKGap(t, tfBin, dir, env, name)
	}
}

// knownSDKGaps lists fixture files whose resources fail only because the
// provider's SDK cannot handle what the mock answers (following the portal
// spec, or the real API where it is known to break the spec), each with
// the sakumock issue tracking it and a marker of the expected error. They are
// left out of the main run and applied on their own, where the failure must
// still reproduce; once one applies cleanly, remove its entry. The files stay
// in place, so `sakumock docs terraform` keeps showing them.
var knownSDKGaps = map[string]struct{ issue, marker string }{
	// A route with no group ACL reads as {"groups":[],"isACLEnabled":false},
	// as the real API answers; the SDK rejects the empty group list.
	"apigw.tf": {
		issue:  "https://github.com/sacloud/sakumock/issues/308",
		marker: "groups (array: len 0 less than minimum 1)",
	},
}

// stageFixture copies the fixture files accepted by include (state and Go
// files are never copied) into a fresh directory and returns it.
func stageFixture(t *testing.T, fixture string, include func(name string) bool) string {
	t.Helper()
	entries, err := os.ReadDir(fixture)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || strings.Contains(name, ".tfstate") || filepath.Ext(name) == ".go" || !include(name) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(fixture, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func terraform(tfBin, dir string, env []string, stdout io.Writer, args ...string) *exec.Cmd {
	cmd := exec.Command(tfBin, args...)
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = stdout, stdout
	return cmd
}

// applyPlanDestroy is the end-to-end cycle: apply, a plan that must show no
// changes, then destroy.
func applyPlanDestroy(t *testing.T, tfBin, dir string, env []string) {
	t.Helper()
	runTF := func(args ...string) {
		t.Helper()
		if err := terraform(tfBin, dir, env, os.Stdout, args...).Run(); err != nil {
			t.Fatalf("terraform %s: %v", strings.Join(args, " "), err)
		}
	}

	t.Cleanup(func() {
		_ = terraform(tfBin, dir, env, io.Discard, "destroy", "-auto-approve", "-no-color", "-input=false").Run()
	})

	runTF("init", "-no-color", "-input=false")
	runTF("apply", "-auto-approve", "-no-color", "-input=false")

	// A plan right after apply must show no changes (exit 0). Exit code 2 means
	// a diff — a mock that did not round-trip a field the provider reads back.
	if err := terraform(tfBin, dir, env, os.Stdout, "plan", "-detailed-exitcode", "-no-color", "-input=false").Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 2 {
			t.Fatal("terraform plan after apply shows a diff: a mock is not round-tripping a field")
		}
		t.Fatalf("terraform plan: %v", err)
	}

	runTF("destroy", "-auto-approve", "-no-color", "-input=false")
}

// expectSDKGap applies a knownSDKGaps file on its own and checks that it still
// fails with the expected error.
func expectSDKGap(t *testing.T, tfBin, dir string, env []string, name string) {
	t.Helper()
	gap := knownSDKGaps[name]
	if err := terraform(tfBin, dir, env, os.Stdout, "init", "-no-color", "-input=false").Run(); err != nil {
		t.Fatalf("terraform init (%s): %v", name, err)
	}
	t.Cleanup(func() {
		_ = terraform(tfBin, dir, env, io.Discard, "destroy", "-auto-approve", "-no-color", "-input=false").Run()
	})

	var out bytes.Buffer
	err := terraform(tfBin, dir, env, io.MultiWriter(os.Stdout, &out), "apply", "-auto-approve", "-no-color", "-input=false").Run()
	if err == nil {
		t.Errorf("%s applies cleanly: the SDK gap (%s) is resolved; remove it from knownSDKGaps", name, gap.issue)
		return
	}
	// Terraform wraps long error lines; compare with whitespace collapsed.
	if !strings.Contains(strings.Join(strings.Fields(out.String()), " "), gap.marker) {
		t.Errorf("%s failed, but not with the known SDK gap %q (%s): %v", name, gap.marker, gap.issue, err)
		return
	}
	t.Logf("%s: known SDK gap (%s) still reproduces", name, gap.issue)
}

// freeAddrs returns n distinct currently-free loopback addresses. All
// listeners are held open until every port is allocated, so the kernel cannot
// hand the same port out twice (closing between allocations allows reuse).
// There is still a small window between closing them and sakumock binding,
// which is acceptable for a test and far less likely than a clash on a fixed
// port.
func freeAddrs(t *testing.T, n int) []string {
	t.Helper()
	addrs := make([]string, 0, n)
	listeners := make([]net.Listener, 0, n)
	defer func() {
		for _, l := range listeners {
			_ = l.Close()
		}
	}()
	for range n {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("allocate free port: %v", err)
		}
		listeners = append(listeners, l)
		addrs = append(addrs, l.Addr().String())
	}
	return addrs
}

// stopProcess sends SIGTERM and waits for the process to exit, force-killing it
// if it does not stop in time so a stuck child can never hang the test.
func stopProcess(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}
}

func waitPort(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s to listen", addr)
}

func readEnvFile(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open env file: %v", err)
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read env file: %v", err)
	}
	return out
}
