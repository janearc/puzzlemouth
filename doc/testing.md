# Testing a consuming tool

Use the same tool builder in `main` and in tests. Pass handler dependencies
as interfaces. `pzmtest.Run` gives the builder a fresh gomock controller,
dispatches the command through `Tool.Invoke`, and verifies expectations at
test cleanup. The fixture defaults to empty input, an empty config tree and
a noninteractive terminal.

```go
fixture := pzmtest.NewFixture("say").WithInput("hello\n").WithConfig(files)
result := pzmtest.Run(t, build, fixture)
if result.Code() != 0 || result.Output() != want {
	t.Fatalf("exit %d, stdout %q, stderr %q", result.Code(), result.Output(), result.Errors())
}
```

Use `WithTerminal(true)` to exercise a command that requires a terminal.
Use exact counts for gomock expectations.

Pin go.uber.org/mock/mockgen as a Go tool in the consuming module. Run
pzmtest.Mocks(ctx, moduleDir, true) to generate package-local test mocks.
Commit them alongside their interfaces. The check regenerates output for
interfaces in the active Go build and compares the bytes. Generated filenames and headers carry source build constraints. Run generation
on each supported build configuration. Inactive source files keep their mocks.

Use `pzmtest.CheckProject(ctx, moduleDir, exampleDir, tool, workloads...)` in
a native integration test. It checks parser imports, generated mocks,
expectation calls and executable example declarations. Supply a CPUWorkload
for every heavy verb. Run the CPU check in an isolated process with disposable
input and state. CPUWorkload.WithReport can record the actual measurements.
See [CPU shares](share.md) for the measurement and its limits.

Import `github.com/janearc/puzzlemouth/pzmtest/unit` and call
`unit.Run(ctx, moduleDir, pkg, pattern, log)` for portable unit suites. Use a finite context deadline. The host builds one Go test package for
WASI. Inside the guest, time is synthetic, no host files or network are
available, and attempted file access, sockets or process launches fail the
run even if the test ignores the error. A filter that runs no tests fails.
For a subtest pattern such as `^TestOptions$/^present$`, the guest must run the matching subtest.
Running only its parent produces `no unit tests ran`. Go considers alternations
from left to right. For a leaf test named `TestClock`, `TestClock/missing|TestClock`
visits it as a parent. `TestClock|TestClock/missing` selects the leaf itself.
This runner requires Go code and dependencies buildable for wasip1/wasm.

Keep native integration tests in a separate package or select them with a
distinct `TestE2E` prefix. `pzmtest.BuildE2E(t, moduleDir, "./cmd/tool")` builds once
in a temporary directory and returns a runner accepting a context, argv and
standard input. Its Result captures the exit code and both streams from the
real executable. Use these tests to exercise real processes,
files, signals and platform integrations. Ordinary go test by itself runs
natively and does not activate the unit sandbox.
