// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package control_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/janearc/puzzlemouth/daemon"
	"github.com/janearc/puzzlemouth/daemon/internal/control"
	"github.com/janearc/puzzlemouth/internal/policy"
)

// TestRecentLogsKeepTheLast128IndependentRecords
//
//	tests: Records.Write, Records.Snapshot
//	behaviour: the log keeps the newest records as copies and snapshots do not change
//	ft:id=control.control.recent_logs_keep_the_last128_independent_records
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestRecentLogsKeepTheLast128IndependentRecords(t *testing.T) {
	var logbook control.Records
	capacity := policy.Int("daemon-log-capacity")
	extra := len([]string{"evict first", "evict second"})
	for i := range capacity + extra {
		record := []byte(strconv.Itoa(i))
		written, err := logbook.Write(record)
		if written != len(record) || err != nil {
			t.Fatal(written, err)
		}
		record[firstByte] = '?'
	}
	first := logbook.Snapshot()
	if len(first) != capacity || string(first[oldest]) != strconv.Itoa(extra) || string(first[len(first)-one]) != strconv.Itoa(capacity+extra-one) {
		t.Fatal(first)
	}
	next := strconv.Itoa(capacity + extra)
	_, _ = logbook.Write([]byte(next))
	if string(first[oldest]) != strconv.Itoa(extra) || string(logbook.Snapshot()[oldest]) != strconv.Itoa(extra+one) {
		t.Fatal("snapshot moved")
	}
}

// TestControlRequiresReadableCredentialsAndValidRequest
//
//	tests: Endpoint.Request
//	behaviour: a missing token or an invalid method is an error with no output
//	ft:id=control.control.control_requires_readable_credentials_and_valid_request
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestControlRequiresReadableCredentialsAndValidRequest(t *testing.T) {
	dir := t.TempDir()
	service := control.Endpoint(controlProbePort)
	var out bytes.Buffer
	err := service.Request(t.Context(), dir, "GET", "status", &out)
	if !os.IsNotExist(err) || out.String() != "" {
		t.Fatal(err, out.String())
	}
	if err := os.WriteFile(filepath.Join(dir, control.TokenFile), []byte("token"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := service.Request(t.Context(), dir, "\n", "status", &out); err == nil || !strings.Contains(err.Error(), "method") {
		t.Fatal(err)
	}
}

// TestControlTransportBounds
//
//	tests: control.Server
//	behaviour: each server gets the policy timeouts and is independent of the others
//	ft:id=control.control.control_transport_bounds
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestControlTransportBounds(t *testing.T) {
	server := control.Server(http.NotFoundHandler())
	if server.ReadHeaderTimeout != seconds("daemon-header-seconds") || server.WriteTimeout != seconds("daemon-write-seconds") || server.IdleTimeout != seconds("daemon-idle-seconds") {
		t.Fatalf("server timeouts %s/%s/%s", server.ReadHeaderTimeout, server.WriteTimeout, server.IdleTimeout)
	}
	other := control.Server(http.NotFoundHandler())
	server.WriteTimeout = 0
	if other.WriteTimeout != seconds("daemon-write-seconds") {
		t.Fatalf("changing the first server changed the second server's write timeout to %v", other.WriteTimeout)
	}
}

// TestClientPropagatesCancelledNetworkOperation
//
//	tests: Endpoint.Request
//	behaviour: a cancelled context is returned as the error with no output
//	ft:id=control.control.client_propagates_cancelled_network_operation
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestClientPropagatesCancelledNetworkOperation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, control.TokenFile), []byte("a"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out bytes.Buffer
	err := (control.Endpoint(controlProbePort)).Request(ctx, dir, http.MethodGet, "health", &out)
	if !errors.Is(err, context.Canceled) || out.String() != "" {
		t.Fatal(out.String(), err)
	}
}

// TestLaunchReapsTheChildAndReportsWhyItWasNotReady
//
//	tests: Endpoint.Launch
//	behaviour: a child that is missing, exits or stalls is reaped and the cause returned
//	ft:id=control.control.launch_reaps_the_child_and_reports_why_it_was_not_ready
//	ft:role=correctness
//	ft:inputs=temp-files;env;child-process
//	ft:constraints=wall-clock
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestLaunchReapsTheChildAndReportsWhyItWasNotReady(t *testing.T) {
	const env = "PZM_LAUNCH_TEST_CHILD"
	if mode := os.Getenv(env); mode != "" {
		switch mode {
		case "success":
			return
		case "failed":
			os.Exit(childFailure)
		case "timeout":
			time.Sleep(seconds("daemon-grace-seconds"))
			return
		}
	}
	service := control.Endpoint(controlProbePort)
	dir := t.TempDir()
	cmd := exec.Command(filepath.Join(dir, "missing-daemon"))
	if err := service.Launch(t.Context(), command{cmd}.open, dir, io.Discard); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	for _, mode := range []string{"success", "failed", "timeout"} {
		cmd := exec.Command(os.Args[executableSlot], "-test.run=^TestLaunchReapsTheChildAndReportsWhyItWasNotReady$")
		cmd.Env = append(os.Environ(), env+"="+mode, "GORACE=atexit_sleep_ms=0")
		timeout := seconds("daemon-client-seconds")
		if mode == "timeout" {
			timeout = millis("daemon-test-child-timeout-ms")
		}
		ctx, cancel := context.WithTimeout(t.Context(), timeout)
		err := service.Launch(ctx, command{cmd}.open, dir, io.Discard)
		cancel()
		if err == nil || cmd.ProcessState == nil {
			t.Fatal(mode, err, cmd.ProcessState)
		}
		switch mode {
		case "success":
			if !strings.Contains(err.Error(), "exited before ready") {
				t.Fatal(err)
			}
		case "failed":
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != childFailure {
				t.Fatal(err)
			}
		case "timeout":
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal(err)
			}
		}
	}
}

// TestStartRejectsAHealthyDifferentProcess
//
//	tests: Endpoint.Launch
//	behaviour: health from a process other than the new child never counts as ready
//	anti-test of: TestReadinessIdentifiesTheNewChild
//	ft:id=control.control.start_rejects_a_healthy_different_process
//	ft:role=correctness
//	ft:inputs=temp-files;env;child-process
//	ft:constraints=wall-clock
//	ft:objective=none
//	added: 2026-12-05
func TestStartRejectsAHealthyDifferentProcess(t *testing.T) {
	var hits foreignHealth
	server := httptest.NewServer(&hits)
	defer server.Close()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, control.TokenFile), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	service := endpointOf(server.Listener)
	cmd := exec.Command(os.Args[executableSlot], "-test.run=^TestLaunchReapsTheChildAndReportsWhyItWasNotReady$")
	cmd.Env = append(os.Environ(), "PZM_LAUNCH_TEST_CHILD=timeout")
	defer killChild(cmd)
	ctx, cancel := context.WithTimeout(t.Context(), millis("daemon-test-foreign-timeout-ms"))
	defer cancel()
	var out bytes.Buffer
	if err := service.Launch(ctx, command{cmd}.open, dir, &out); !errors.Is(err, context.DeadlineExceeded) || hits.count.Load() == unseen || out.String() != "" {
		t.Fatalf("foreign health requests %d, output %q, error %v", hits.count.Load(), out.String(), err)
	}
}

// TestStartPreservesExecutableLookupFailure
//
//	tests: Endpoint.Launch, Executable.ServeCommand
//	behaviour: a failed executable lookup reaches the caller unchanged with no output
//	ft:id=control.control.start_preserves_executable_lookup_failure
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestStartPreservesExecutableLookupFailure(t *testing.T) {
	// Linux can fail to resolve /proc/self/exe in a restricted mount namespace.
	failure := lookupFailure{&os.PathError{Op: "readlink", Path: "/proc/self/exe", Err: os.ErrNotExist}}
	var out bytes.Buffer
	service := control.Endpoint(controlProbePort)
	err := service.Launch(t.Context(), control.Executable(failure.lookup).ServeCommand, t.TempDir(), &out)
	if !errors.Is(err, failure.err) || out.String() != "" {
		t.Fatal(out.String(), err)
	}
}

const controlProbePort = 1 // Defined port used only in negative fixtures that fail before reaching a listener.

type lookupFailure struct{ err error }

func (failure lookupFailure) lookup() (string, error) { return "", failure.err }

type command struct{ cmd *exec.Cmd }

func (child command) open() (*exec.Cmd, error) { return child.cmd, nil }

func endpointOf(listener net.Listener) control.Endpoint {
	address := listener.Addr().(*net.TCPAddr)
	return control.Endpoint(address.Port)
}

func seconds(name string) time.Duration { return time.Duration(policy.Int(name)) * time.Second }

const childPort = "PZM_CONTROL_FIXTURE_PORT"
const childState = "PZM_CONTROL_FIXTURE_DIR"

// TestMain turns this test binary into a real service when relaunched by Launch.
func TestMain(suite *testing.M) {
	if port := os.Getenv(childPort); port != "" && slices.Equal(os.Args[argumentsBegin:], []string{"serve"}) {
		number, err := strconv.ParseUint(port, decimal, 16)
		if err != nil {
			panic(err)
		}
		err = daemon.New(uint16(number)).Serve(context.Background(), os.Getenv(childState))
		if err != nil {
			panic(err)
		}
		return
	}
	os.Exit(suite.Run())
}

const decimal = 10       // Defined base of a decimal TCP port.
const argumentsBegin = 1 // Defined offset after the executable in os.Args.

// TestReadinessIdentifiesTheNewChild
//
//	tests: Endpoint.Launch, Executable.ServeCommand, Endpoint.Request
//	behaviour: launch reports the process id that the new service's health gives
//	ft:id=control.control.readiness_identifies_the_new_child
//	ft:role=correctness
//	ft:inputs=temp-files;env;child-process
//	ft:constraints=wall-clock
//	ft:objective=none
//	added: 2026-12-06
func TestReadinessIdentifiesTheNewChild(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	endpoint := endpointOf(listener)
	listener.Close()
	dir := t.TempDir()
	portText := strconv.Itoa(int(endpoint))
	t.Setenv(childPort, portText)
	t.Setenv(childState, dir)
	var result bytes.Buffer
	ctx, cancel := context.WithTimeout(t.Context(), seconds("daemon-test-wait-seconds"))
	defer cancel()
	if err := endpoint.Launch(ctx, control.Executable(os.Executable).ServeCommand, dir, &result); err != nil {
		t.Fatal(err)
	}
	var health bytes.Buffer
	err = endpoint.Request(ctx, dir, "GET", "health", &health)
	stopErr := endpoint.Request(ctx, dir, "POST", "stop", io.Discard)
	var state struct{ PID int }
	if err != nil || stopErr != nil {
		t.Fatal(err, stopErr)
	}
	if err := json.Unmarshal(health.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if result.String() != fmt.Sprintf("started service %d\n", state.PID) {
		t.Fatal(result.String(), state.PID)
	}
}

const (
	firstByte      = 0 // Defined offset of the first character in the recorded decimal string.
	oldest         = 0 // Defined position of the oldest entry in a chronological snapshot.
	one            = 1 // Defined one record in a log or request.
	executableSlot = 0 // Defined position of the executable name in os.Args.
	childFailure   = 7 // Defined exit code of the failed test child.
	unseen         = 0 // Defined count before any authenticated health request arrives.
)

type foreignHealth struct{ count atomic.Int32 }

func (probe *foreignHealth) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	if request.URL.Path == "/health" && request.Header.Get("Authorization") == "Bearer test" {
		probe.count.Add(one)
	}
	fmt.Fprintf(response, `{"pid":%d,"state":"running"}`, os.Getpid())
}

func killChild(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}
func millis(name string) time.Duration { return time.Duration(policy.Int(name)) * time.Millisecond }

// net/http sets the client's deadline on the outgoing request before calling
// RoundTrip. Observe that boundary without a multi-second sleeping server.
//
//	tests: Endpoint.Request
//	behaviour: a request gets the client timeout unless the caller's deadline is sooner
//	ft:id=control.control.control_request_has_its_own_timeout
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=wall-clock
//	ft:objective=none
//	added: 2026-12-06
func TestControlRequestHasItsOwnTimeout(t *testing.T) {
	probe := deadlineProbe{previous: http.DefaultTransport}
	http.DefaultTransport = &probe
	t.Cleanup(probe.restore)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, control.TokenFile), []byte("token"), 0600); err != nil {
		t.Fatal(err)
	}
	timeout := seconds("daemon-client-seconds")
	start := time.Now()
	var endpoint control.Endpoint
	err := endpoint.Request(t.Context(), dir, http.MethodGet, "health", io.Discard)
	end := time.Now()
	if !errors.Is(err, errObserved) || !probe.set || probe.deadline.Before(start.Add(timeout)) || probe.deadline.After(end.Add(timeout)) {
		t.Fatalf("deadline %v present=%v, expected %s after request start; err=%v", probe.deadline, probe.set, timeout, err)
	} // A caller may impose a shorter deadline than the client's upper bound.
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	shorter, _ := ctx.Deadline()
	probe.set = false
	err = endpoint.Request(ctx, dir, http.MethodGet, "health", io.Discard)
	if !errors.Is(err, errObserved) || !probe.set || !probe.deadline.Equal(shorter) {
		t.Fatalf("caller deadline %v replaced by %v; err=%v", shorter, probe.deadline, err)
	}

}

type deadlineProbe struct {
	previous http.RoundTripper
	deadline time.Time
	set      bool
}

var errObserved = errors.New("request reached the transport")

func (probe *deadlineProbe) RoundTrip(request *http.Request) (*http.Response, error) {
	probe.deadline, probe.set = request.Context().Deadline()
	return nil, errObserved
}
func (probe *deadlineProbe) restore() { http.DefaultTransport = probe.previous }
