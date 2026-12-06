# Running a local service

Register the service on the tool that main runs. Choose a stable, nonzero
port and register each pair of lifecycle callbacks in startup order.

```go
service := daemon.New(port).WithHook(start, stop)
service.WithReporter(reporter).Declare(tool)
```

Each callback takes a `context.Context` and a `daemon.Runtime` and returns
an error. Either callback may be nil. Use `runtime.Logger()` for structured
logging through slog and zap, and `runtime.Metrics()` for the tally scope.
If the service has no reporter, call `service.Declare(tool)` directly.

| Command | Result |
| --- | --- |
| serve | Starts hooks in declaration order and serves in the foreground. |
| start | Launches this executable's serve command in the background. Returns after the new child's PID is confirmed through health. |
| health, status | Return JSON with the PID and running state. |
| logs | Returns the last 128 structured log entries from the current service process. |
| stop | Requests shutdown and returns its acknowledgement. |

SIGINT, SIGTERM and stop trigger graceful shutdown. Hooks stop in reverse
order. Startup failure rolls back components already started. Hooks must
honor their context deadlines. serve, start and stop also accept --dry-run.

Control requests use HTTP on 127.0.0.1. The running service publishes a
private bearer token in the tool's state directory. The client reads it for
each request. This interface assumes a state directory owned by the user.

Control clients allow three seconds per request. The server allows three
seconds for request headers, five for a response write and thirty for an
idle connection. Startup and graceful shutdown each use ten-second deadlines.
