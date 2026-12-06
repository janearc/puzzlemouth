package daemon_test

import (
	"os"

	"github.com/janearc/puzzlemouth/daemon"
	"github.com/janearc/puzzlemouth/internal/policy"
	"github.com/janearc/puzzlemouth/pzm"
)

// examplePort is the port assigned to the sample service.
var examplePort = uint16(policy.Int("daemon-example-port"))

func Example_service() {
	tool := pzm.New("worker", "local service", "", "", "", "")
	daemon.New(examplePort).Declare(tool)
	for _, name := range []string{"start", "serve", "stop"} {
		tool.Run([]string{name, "--dry-run"}, os.Stdout, os.Stderr)
	}
	// Output:
	// would start the local service
	// would serve the local service
	// would stop the local service
}
