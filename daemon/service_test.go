// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package daemon_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/janearc/puzzlemouth/daemon"
	"github.com/janearc/puzzlemouth/daemon/internal/control"
	"github.com/janearc/puzzlemouth/pzm"
	"github.com/uber-go/tally/v4"
	"go.uber.org/goleak"

	"net"
	"net/http"

	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/janearc/puzzlemouth/internal/policy"
)

func TestMain(suite *testing.M) {
	if value := os.Getenv("PZM_PRIVATE_DAEMON_TEST_PORT"); value != "" {
		port, err := strconv.ParseUint(value, decimalPort, 16)
		if err != nil {
			panic(err)
		}
		tool := pzm.New("worker", "local service", "", "", "", "")
		daemon.New(uint16(port)).Declare(tool)
		os.Exit(tool.Run(os.Args[argsBegin:], os.Stdout, os.Stderr))
	}
	goleak.VerifyTestMain(suite, goleak.IgnoreCurrent())
}

// TestLifecycleAndControl
//
//	tests: daemon.New, Service.WithReporter, Service.WithHook, Service.Serve, Endpoint.Request
//	behaviour: a served daemon guards control with a token and stops its hooks in reverse order
//	ft:id=daemon.service.lifecycle_and_control
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=wall-clock
//	ft:objective=none
//	added: 2026-12-05
func TestLifecycleAndControl(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	reporter := new(counterReporter)
	port := tcpPort(listener)
	service := daemon.New(port).WithReporter(reporter)
	endpoint := control.Endpoint(port)
	listener.Close()
	order := new(events)
	components := []string{"first", "second"}
	for _, name := range components {
		component := component{order, name}
		service = service.WithHook(component.start, component.stop)
	}
	dir := filepath.Join(t.TempDir(), "service")
	ctx, cancel := context.WithTimeout(context.Background(), seconds("daemon-test-wait-seconds"))
	defer cancel()
	stopped := make(chan error, oneResult)
	go runService(service, ctx, dir, stopped)
	waitReady(t, ctx, endpoint, dir, stopped)
	assertCredential(t, dir)
	checkControls(t, ctx, endpoint, dir)
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if counter, ok := reporter.values.Load("control_requests"); !ok || counter.(*atomic.Int64).Load() != wantRequests {
		t.Fatalf("control_requests %v", counter)
	}
	if counter, ok := reporter.values.Load("component_starts"); !ok || counter.(*atomic.Int64).Load() != int64(len(components)) {
		t.Fatalf("component_starts %v", counter)
	}
	if !slices.Equal(order.names, []string{"start first", "start second", "stop second", "stop first"}) {
		t.Fatal(order)
	}
}

// TestStartupFailureRollsBack
//
//	tests: Service.WithHook, Service.Serve
//	behaviour: a failing start hook returns its error after the earlier hook is stopped
//	anti-test of: TestLifecycleAndControl
//	ft:id=daemon.service.startup_failure_rolls_back
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=wall-clock
//	ft:objective=none
//	added: 2026-12-05
func TestStartupFailureRollsBack(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := tcpPort(listener)
	listener.Close()
	probe := new(rollback)
	service := daemon.New(port).WithHook(probe.start, probe.stop).WithHook(probe.fail, nil)
	if err := service.Serve(refusalContext(t), t.TempDir()); !errors.Is(err, errStartup) || !probe.stopped {
		t.Fatal(probe.stopped, err)
	}
	http.DefaultClient.CloseIdleConnections()
}

// TestDetachedCommands
//
//	tests: Service.Declare, pzm.Tool.Run
//	behaviour: start detaches a child that status, health, logs and stop then reach
//	ft:id=daemon.service.detached_commands
//	ft:role=correctness
//	ft:inputs=temp-files;env;child-process
//	ft:constraints=wall-clock
//	ft:objective=none
//	added: 2026-12-05
func TestDetachedCommands(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	dir := t.TempDir()
	env := append(os.Environ(), "HOME="+dir, "USERPROFILE="+dir, "PZM_PRIVATE_DAEMON_TEST_PORT="+strconv.Itoa(port))
	client := processClient{env}
	run := client.run
	start, err := run("start")
	if err != nil {
		t.Fatal(start, err)
	}
	t.Cleanup(client.stop)
	var pid int
	if _, err := fmt.Sscanf(start, "started service %d", &pid); err != nil || pid <= noPID {
		t.Fatal(start, err)
	}
	client.check(t, pid)
	if raw, err := run("start"); err == nil {
		t.Fatalf("duplicate start succeeded: %s", raw)
	}
	stop, err := run("stop")
	if err != nil || !strings.Contains(stop, "stopping") {
		t.Fatal(stop, err)
	}
	deadline := time.Now().Add(seconds("daemon-test-wait-seconds"))
	for {
		if _, err := run("health"); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("still running after stop")
		}
		time.Sleep(millis("daemon-test-stop-poll-ms"))
	}
}

// TestServiceRefusesNoPortAndUnusableState
//
//	tests: Service.Serve, daemon.New
//	behaviour: a zero port, a taken port and a file as state directory are each refused
//	ft:id=daemon.service.service_refuses_no_port_and_unusable_state
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=wall-clock
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestServiceRefusesNoPortAndUnusableState(t *testing.T) {
	service := daemon.Service{}
	if err := service.Serve(refusalContext(t), t.TempDir()); err == nil || !strings.Contains(err.Error(), "nonzero port") {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	service = daemon.New(tcpPort(listener))
	var listenErr *net.OpError
	if err := service.Serve(refusalContext(t), t.TempDir()); !errors.As(err, &listenErr) || listenErr.Op != "listen" {
		t.Fatalf("expected occupied listening address, got %v", err)
	}
	listener.Close()
	state := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(state, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	var pathErr *os.PathError
	if err := service.Serve(refusalContext(t), state); !errors.As(err, &pathErr) || pathErr.Path != state {
		t.Fatalf("expected state directory failure for %s, got %v", state, err)
	}
}

// Test reporter receives counters from the real tally scope on shutdown.
type counterReporter struct {
	tally.StatsReporter
	values sync.Map
}

func (reporter *counterReporter) Capabilities() tally.Capabilities      { return reporter }
func (*counterReporter) Reporting() bool                                { return true }
func (*counterReporter) Tagging() bool                                  { return true }
func (*counterReporter) Flush()                                         {}
func (*counterReporter) ReportGauge(string, map[string]string, float64) {}
func (reporter *counterReporter) ReportCounter(name string, _ map[string]string, delta int64) {
	counter, _ := reporter.values.LoadOrStore(name, new(atomic.Int64))
	counter.(*atomic.Int64).Add(delta)
}

// TestCredentialPublicationFailurePreventsStartup
//
//	tests: Service.Serve, Service.WithHook
//	behaviour: an unwritable token stops startup before any hook and leaves no staging file
//	ft:id=daemon.service.credential_publication_failure_prevents_startup
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=wall-clock
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestCredentialPublicationFailurePreventsStartup(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	service := daemon.New(tcpPort(ln)).WithHook(startupProbe{t}.forbidden, nil)
	ln.Close()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, control.TokenFile), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := service.Serve(ctx, dir); err == nil {
		t.Fatal("service started with a directory in place of its credential")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != oneResult || files[onlyFile].Name() != control.TokenFile {
		t.Fatalf("credential staging files left behind: %v, %v", files, err)
	}
}

// TestDryRunPreservesAbsentState
//
//	tests: Service.Declare, pzm.Tool.RunWith
//	behaviour: start, serve and stop with --dry-run only say so and create no state
//	ft:id=daemon.service.dry_run_preserves_absent_state
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestDryRunPreservesAbsentState(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tool := pzm.New("worker", "local service", "", "", "", "")
	daemon.New(examplePort).Declare(tool)
	for _, action := range []string{"start", "serve", "stop"} {
		t.Run(action, func(t *testing.T) {
			var out, diagnostics bytes.Buffer
			status := tool.RunWith([]string{action, "--dry-run"}, nil, &out, &diagnostics)
			if status != 0 || out.String() != "would "+action+" the local service\n" || diagnostics.Len() != 0 {
				t.Fatalf("dry run returned %d, stdout %q, stderr %q", status, out.String(), diagnostics.String())
			}
			if _, err := os.Stat(filepath.Join(home, ".local", "state", "worker")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("dry run touched the service state directory: %v", err)
			}
		})
	}
}

// TestServiceCommandsRefuseAnUnavailableHome
//
//	tests: Service.Declare, pzm.Tool.RunWith
//	behaviour: with no home directory a service command fails and prints nothing to stdout
//	ft:id=daemon.service.service_commands_refuse_an_unavailable_home
//	ft:role=correctness
//	ft:inputs=env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestServiceCommandsRefuseAnUnavailableHome(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	_, homeErr := os.UserHomeDir()
	if homeErr == nil {
		t.Skip("platform supplied a home")
	}
	tool := pzm.NewTool("worker", "worker", pzm.NewBuildInfo("", "", "", ""))
	daemon.New(controlProbePort).Declare(tool)
	var out, errs bytes.Buffer
	if code := tool.RunWith([]string{"health"}, nil, &out, &errs); code != handlerError || out.String() != "" || !strings.Contains(errs.String(), homeErr.Error()) {
		t.Fatal(code, out.String(), errs.String())
	}
}

// Another instance can already own the fixed endpoint when start launches its
// child. A successful health response must identify the newly launched child.

func tcpPort(listener net.Listener) uint16 {
	addr := listener.Addr().(*net.TCPAddr)
	return uint16(addr.Port)
}

func (client processClient) check(t *testing.T, pid int) {
	t.Helper()
	run := client.run
	for _, verb := range []string{"status", "health", "logs"} {
		raw, err := run(verb)
		if err != nil {
			t.Fatal(verb, raw, err)
		}
		if verb == "logs" {
			if !strings.Contains(raw, "service started") {
				t.Fatal(raw)
			}
			continue
		}
		var got struct {
			PID   int
			State string
		}
		if err := json.Unmarshal([]byte(raw), &got); err != nil || got.PID != pid || got.State != "running" {
			t.Fatal(raw, err)
		}
	}
}

const (
	executableSlot   = 0  // Defined position of the executable name in os.Args.
	onlyFile         = 0  // Defined index of the only entry after an exact count check.
	argsBegin        = 1  // Defined start of the argument tail after the executable.
	oneResult        = 1  // Defined capacity for a single completed operation.
	decimalPort      = 10 // Defined radix of a decimal port string.
	wantRequests     = 5  // Defined count of authenticated requests in checkControls plus readiness.
	noPID            = 0  // Defined unassigned process identifier.
	handlerError     = 1  // Defined Puzzlemouth exit status for a failing handler.
	controlProbePort = 1  // Defined unused port for the missing-home test; dispatch fails before contact.
)

type events struct {
	mu    sync.Mutex
	names []string
}

func (list *events) record(name string) {
	list.mu.Lock()
	defer list.mu.Unlock()
	list.names = append(list.names, name)
}

type component struct {
	events *events
	name   string
}

func (part component) start(_ context.Context, resources daemon.Runtime) error {
	part.events.record("start " + part.name)
	resources.Logger().Info("ready")
	resources.Metrics().Counter("component_starts").Inc(oneResult)
	return nil
}
func (part component) stop(context.Context, daemon.Runtime) error {
	part.events.record("stop " + part.name)
	return nil
}

type rollback struct{ stopped bool }

func (*rollback) start(context.Context, daemon.Runtime) error      { return nil }
func (probe *rollback) stop(context.Context, daemon.Runtime) error { probe.stopped = true; return nil }
func (*rollback) fail(context.Context, daemon.Runtime) error       { return errStartup }

func runService(service daemon.Service, ctx context.Context, dir string, stopped chan<- error) {
	stopped <- service.Serve(ctx, dir)
}
func waitReady(t *testing.T, ctx context.Context, endpoint control.Endpoint, dir string, stopped <-chan error) {
	t.Helper()
	for {
		if err := endpoint.Request(ctx, dir, "GET", "health", io.Discard); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case err := <-stopped:
			t.Fatal(err)
		case <-time.After(millis("daemon-test-ready-poll-ms")):
		}
	}
}
func assertCredential(t *testing.T, dir string) {
	t.Helper()
	path := filepath.Join(dir, control.TokenFile)
	token, err := os.ReadFile(path)
	if err != nil || len(token) != hex.EncodedLen(sha256.Size) {
		t.Fatalf("expected 256-bit hex control token, got %d bytes (%v)", len(token), err)
	}
	if runtime.GOOS != "windows" {
		assertMode(t, dir, os.FileMode(0700))
		assertMode(t, path, os.FileMode(0600))
	}
}
func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != want {
		t.Fatalf("%s: %v (%v), want %v", path, info, err, want)
	}
}
func checkControls(t *testing.T, ctx context.Context, endpoint control.Endpoint, dir string) {
	t.Helper()
	wrong := t.TempDir()
	if err := os.WriteFile(filepath.Join(wrong, control.TokenFile), []byte("wrong"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"health", "status", "logs", "stop"} {
		if err := endpoint.Request(ctx, wrong, method(action), action, io.Discard); err == nil || !strings.Contains(err.Error(), "401") {
			t.Fatal(action, err)
		}
	}
	if err := endpoint.Request(ctx, dir, "GET", "stop", io.Discard); err == nil || !strings.Contains(err.Error(), "405") {
		t.Fatal(err)
	}
	for _, action := range []string{"status", "logs", "stop"} {
		var out bytes.Buffer
		if err := endpoint.Request(ctx, dir, method(action), action, &out); err != nil || out.String() == "" {
			t.Fatal(action, err)
		}
	}
}
func method(name string) string {
	if name == "stop" {
		return http.MethodPost
	}
	return http.MethodGet
}

type processClient struct{ env []string }

func (client processClient) run(verb string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), seconds("daemon-test-command-seconds"))
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[executableSlot], verb)
	cmd.Env = client.env
	raw, err := cmd.CombinedOutput()
	return string(raw), err
}
func (client processClient) stop() { _, _ = client.run("stop") }

type startupProbe struct{ t *testing.T }

func (probe startupProbe) forbidden(context.Context, daemon.Runtime) error {
	probe.t.Error("started without publishing token")
	return nil
}

func seconds(name string) time.Duration { return time.Duration(policy.Int(name)) * time.Second }
func millis(name string) time.Duration  { return time.Duration(policy.Int(name)) * time.Millisecond }

var errStartup = errors.New("startup failed")

// refusalContext bounds cases that should return before the service starts.
// An accidentally accepted declaration must fail the assertion without hanging the suite.
func refusalContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	t.Cleanup(cancel)
	return ctx
}
