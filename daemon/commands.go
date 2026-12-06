package daemon

import (
	"context"
	"embed"
	"fmt"
	"net/http"
	"os"

	"github.com/janearc/puzzlemouth/daemon/internal/control"
	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

//go:embed example_test.go
var examples embed.FS

// Declare adds serve, start, stop, status, health and logs to the tool.
// Start launches this executable and waits for health to report the new child's PID.
func (service Service) Declare(tool *pzm.Tool) {
	for _, action := range []string{"serve", "start", "stop", "status", "health", "logs"} {
		writes, existing := verb.WritesNothing, verb.LeavesAlone
		if action == "serve" || action == "start" || action == "stop" {
			writes, existing = verb.WritesState, verb.Changes
		}
		tool.Declare(pzm.NewCommand(verb.Name(action), verb.Help(action+" the local service"), verb.Page("# "+action), "Example_service", verb.NewFacts(writes, existing, verb.ThisMachine, verb.NoOne, verb.Light), serviceVerb{service, action}.run).WithArguments().WithExamples(examples))
	}
}

type serviceVerb struct {
	service Service
	name    string
}

// run executes one declared control command with its configured service.
func (command serviceVerb) run(call pzm.Call) error {
	service, action := command.service, command.name

	if call.DryRun() {
		_, err := fmt.Fprintf(call.Out(), "would %s the local service\n", action)
		return err
	}
	dir, err := call.StatePath()
	if err != nil {
		return err
	}
	switch action {
	case "serve":
		return service.Serve(context.Background(), dir)
	case "start":
		ctx, cancel := context.WithTimeout(context.Background(), grace)
		defer cancel()
		return control.Endpoint(service.port).Launch(ctx, control.Executable(os.Executable).ServeCommand, dir, call.Out())
	case "stop":
		return control.Endpoint(service.port).Request(context.Background(), dir, http.MethodPost, action, call.Out())
	default:
		return control.Endpoint(service.port).Request(context.Background(), dir, http.MethodGet, action, call.Out())
	}
}
