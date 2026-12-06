// Package daemon runs a Puzzlemouth service with ordered startup, reverse
// shutdown, structured logs and a loopback control endpoint.
package daemon

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"

	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"

	"syscall"
	"time"

	"github.com/janearc/puzzlemouth/daemon/internal/control"
	"github.com/janearc/puzzlemouth/internal/atomicfile"
	"github.com/janearc/puzzlemouth/internal/policy"
	"github.com/uber-go/tally/v4"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/exp/zapslog"
	"go.uber.org/zap/zapcore"
)

// action runs at a lifecycle boundary with a bounded context.
type action func(context.Context, Runtime) error
type hook struct{ start, stop action }

// Runtime contains shared logging and metrics for the service.
type Runtime struct {
	logger  *slog.Logger
	metrics tally.Scope
}

// Logger returns the service's structured logger.
func (runtime Runtime) Logger() *slog.Logger { return runtime.logger }

// Metrics returns the service's shared metrics scope.
func (runtime Runtime) Metrics() tally.Scope { return runtime.metrics }

// Service listens on a fixed loopback port and owns its control verbs.
type Service struct {
	port     uint16
	hooks    []hook
	reporter tally.StatsReporter
}

// New declares a service with a stable, nonzero port.
func New(port uint16) Service { return Service{port: port} }

// WithHook appends lifecycle callbacks. Either callback may be nil.
// Hooks start in registration order and stop in reverse order.
func (service Service) WithHook(start, stop func(context.Context, Runtime) error) Service {
	service.hooks = append(slices.Clip(service.hooks), hook{start, stop})
	return service
}

// WithReporter enables periodic tally reporting.
func (service Service) WithReporter(reporter tally.StatsReporter) Service {
	service.reporter = reporter
	return service
}

type status struct {
	PID   int    `json:"pid"`
	State string `json:"state"`
}

var grace = time.Duration(policy.Int("daemon-grace-seconds")) * time.Second

const autoPort = 0 // Defined port number that asks net.Listen to choose an ephemeral port.

// Serve runs until ctx ends, a termination signal arrives, or stop is
// requested. State must be a directory owned by the service's user.
func (service Service) Serve(ctx context.Context, state string) error {
	if service.port == autoPort {
		return errors.New("daemon needs a fixed nonzero port")
	}
	listener, err := net.Listen("tcp4", control.Endpoint(service.port).Address())
	if err != nil {
		return err
	}
	defer listener.Close()
	token, err := publishToken(state)
	if err != nil {
		return err
	}
	// Leave the token in place. The next listener replaces it atomically.
	ctx, cancel := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer cancel()
	logs := new(control.Records)
	scope := tally.NoopScope
	if service.reporter != nil {
		var closer io.Closer
		scope, closer = tally.NewRootScope(tally.ScopeOptions{Reporter: service.reporter}, time.Second)
		defer closer.Close()
	}
	runtime := Runtime{serviceLogger(logs), scope}
	hooks := lifecycle{service.hooks, runtime}
	app := fx.New(fx.NopLogger, fx.Invoke(hooks.register))
	start, done := context.WithTimeout(ctx, grace)
	err = app.Start(start)
	done()
	if err != nil {
		return err
	}
	runtime.logger.Info("service started")
	control := controller{logs: logs, cancel: cancel, token: []byte("Bearer " + token), metrics: scope}
	serveErr := control.serve(ctx, listener)
	stopHooks, cancelHooks := context.WithTimeout(context.Background(), grace)
	defer cancelHooks()
	return errors.Join(serveErr, app.Stop(stopHooks))
}

// serviceLogger writes JSON records for the control endpoint.
func serviceLogger(logs *control.Records) *slog.Logger {
	encoder := zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig())
	core := zapcore.NewCore(encoder, zapcore.AddSync(logs), zap.InfoLevel)
	return slog.New(zapslog.NewHandler(core))
}

type lifecycle struct {
	hooks   []hook
	runtime Runtime
}

// register binds declared callbacks to fx in declaration order.
func (life lifecycle) register(lc fx.Lifecycle) {
	for _, decl := range life.hooks {
		var bound fx.Hook
		if decl.start != nil {
			bound.OnStart = callback{decl.start, life.runtime}.invoke
		}
		if decl.stop != nil {
			bound.OnStop = callback{decl.stop, life.runtime}.invoke
		}
		lc.Append(bound)
	}
}

type callback struct {
	run     action
	runtime Runtime
}

// invoke supplies the shared runtime to a single component callback.
func (cb callback) invoke(ctx context.Context) error { return cb.run(ctx, cb.runtime) }

type serverResult struct {
	err     error
	stopped chan struct{}
}

// serve records the server's exit before notifying the shutdown path.
func (result *serverResult) serve(server *http.Server, listener net.Listener) {
	result.err = server.Serve(listener)
	close(result.stopped)
}

// controller authenticates every request before dispatching its endpoint.
type controller struct {
	logs    *control.Records
	cancel  context.CancelFunc
	token   []byte
	metrics tally.Scope
	mux     *http.ServeMux
}

// handler registers the authenticated loopback endpoints.
func (ctl *controller) handler() http.Handler {
	ctl.mux = http.NewServeMux()
	ctl.mux.HandleFunc("GET /health", ctl.running)
	ctl.mux.HandleFunc("GET /status", ctl.running)
	ctl.mux.HandleFunc("GET /logs", ctl.recent)
	ctl.mux.HandleFunc("POST /stop", ctl.stop)
	return ctl
}

// ServeHTTP authenticates the bearer token before counting and routing the request.
func (ctl *controller) ServeHTTP(response http.ResponseWriter, incoming *http.Request) {
	const equal = 1 // Defined return of ConstantTimeCompare for equal bytes.
	auth := incoming.Header.Get("Authorization")
	if subtle.ConstantTimeCompare([]byte(auth), ctl.token) != equal {
		http.Error(response, "unauthorized", http.StatusUnauthorized)
		return
	}
	const request = 1 // Defined increment for one authenticated request.
	ctl.metrics.Counter("control_requests").Inc(request)
	ctl.mux.ServeHTTP(response, incoming)
}

// reply encodes a control response as JSON.
func reply(response http.ResponseWriter, payload any) {
	response.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(response).Encode(payload)
}

// running identifies this live service process.
func (ctl *controller) running(response http.ResponseWriter, _ *http.Request) {
	reply(response, status{os.Getpid(), "running"})
}

// recent snapshots the bounded structured log.
func (ctl *controller) recent(response http.ResponseWriter, _ *http.Request) {
	reply(response, ctl.logs.Snapshot())
}

// stop acknowledges the request before triggering shutdown.
func (ctl *controller) stop(response http.ResponseWriter, _ *http.Request) {
	reply(response, status{os.Getpid(), "stopping"})
	ctl.cancel()
}

// publishToken atomically replaces the service's 256-bit bearer credential.
func publishToken(state string) (string, error) {
	key := make([]byte, sha256.Size)
	rand.Read(key) // Go fills the entire buffer or terminates the process
	token := hex.EncodeToString(key)
	if err := os.MkdirAll(state, 0700); err != nil {
		return "", err
	}
	// Publish by rename so a concurrent client never sees a partial token.
	if err := atomicfile.Write(filepath.Join(state, control.TokenFile), strings.NewReader(token)); err != nil {
		return "", err
	}
	return token, nil
}

// serve waits for cancellation or an HTTP failure, then drains active requests.
func (ctl *controller) serve(ctx context.Context, listener net.Listener) error {
	server := control.Server(ctl.handler())
	result := serverResult{stopped: make(chan struct{})}
	go result.serve(server, listener)
	select {
	case <-result.stopped:
	case <-ctx.Done():
	}
	stop, done := context.WithTimeout(context.Background(), grace)
	defer done()
	shutErr := server.Shutdown(stop)
	<-result.stopped
	serveErr := result.err
	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}
	return errors.Join(serveErr, shutErr)
}
