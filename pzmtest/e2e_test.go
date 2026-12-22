// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzmtest_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/janearc/puzzlemouth/internal/policy"
	"github.com/janearc/puzzlemouth/pzmtest"
)

const handlerFailure = 1 // Defined status returned by Puzzlemouth for a handler error.
const success = 0        // Defined process exit status for success.

// TestE2EBuiltCLI
//
//	tests: pzmtest.BuildE2E
//	behaviour: the built tool's help, output, error text and exit status come back
//	ft:id=pzmtest.e2e.e2_e_built_cli
//	ft:role=correctness
//	ft:inputs=temp-files;env;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestE2EBuiltCLI(t *testing.T) {
	dir := t.TempDir()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	mod := fmt.Sprintf("module testtool.local\ngo 1.27.3\nrequire github.com/janearc/puzzlemouth v0.0.0\nreplace github.com/janearc/puzzlemouth => %q\n", root)
	t.Setenv("GOFLAGS", "-mod=mod -p=1")
	src := `package main
import("fmt";"io";"os";"github.com/janearc/puzzlemouth/pzm";"github.com/janearc/puzzlemouth/verb")
func main(){
 t:=pzm.NewTool("sample","reads input",pzm.NewBuildInfo("", "", "", ""))
 t.Declare(pzm.NewCommand("read", "read input", "# Read", "Example_read", verb.NewFacts(verb.WritesNothing,verb.LeavesAlone,verb.ThisMachine,verb.NoOne,verb.Light), func(c pzm.Call)error{if _,err:=io.Copy(c.Out(),c.In());err!=nil{return err};return fmt.Errorf("fixture error")}))
 os.Exit(t.Run(os.Args[1:],os.Stdout,os.Stderr))
}`
	for name, body := range map[string]string{"go.mod": mod, "main.go": src} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := pzmtest.BuildE2E(t, dir, ".")
	help := run(t.Context(), []string{"--help"}, "")
	if help.Code() != success || !strings.Contains(help.Output(), "read input") || help.Errors() != "" {
		t.Fatal(help)
	}
	got := run(t.Context(), []string{"read"}, "input\n")
	if got.Code() != handlerFailure || got.Output() != "input\n" || got.Errors() != "sample read: fixture error\n" {
		t.Fatal(got)
	}
}

// TestBuildE2ERequiresAnEndToEndName
//
//	tests: pzmtest.BuildE2E
//	behaviour: a test whose name does not start with TestE2E is stopped
//	ft:id=pzmtest.e2e.build_e2_e_requires_an_end_to_end_name
//	ft:role=correctness
//	ft:inputs=env;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestBuildE2ERequiresAnEndToEndName(t *testing.T) {
	if os.Getenv("PZM_E2E_NAME_PROBE") == "1" {
		pzmtest.BuildE2E(t, t.TempDir(), ".")
		return
	}
	cmd := exec.CommandContext(t.Context(), os.Args[executableSlot], "-test.run=^TestBuildE2ERequiresAnEndToEndName$")
	cmd.Env = append(os.Environ(), "PZM_E2E_NAME_PROBE=1")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "must start with TestE2E") {
		t.Fatal(err, string(out))
	}
}

// TestE2ERejectsInvalidInputsAndCancellation
//
//	tests: pzmtest.BuildE2E
//	behaviour: a bad package or a run past its deadline fails the test with the reason
//	anti-test of: TestE2EBuiltCLI
//	ft:id=pzmtest.e2e.e2_e_rejects_invalid_inputs_and_cancellation
//	ft:role=correctness
//	ft:inputs=temp-files;env;child-process
//	ft:constraints=wall-clock
//	ft:objective=none
//	added: 2026-12-05
func TestE2ERejectsInvalidInputsAndCancellation(t *testing.T) {
	const key = "PZM_E2E_ERROR_PROBE"
	if mode := os.Getenv(key); mode != "" {
		dir := t.TempDir()
		switch mode {
		case "empty":
			pzmtest.BuildE2E(t, dir, "")
		case "option":
			pzmtest.BuildE2E(t, dir, "-x")
		case "cancel":
			if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nimport \"time\"\nfunc main(){time.Sleep(time.Minute)}\n"), 0600); err != nil {
				t.Fatal(err)
			}
			run := pzmtest.BuildE2E(t, dir, "main.go")
			deadline := time.Duration(policy.Int("e2e-cancel-ms")) * time.Millisecond
			ctx, cancel := context.WithTimeout(t.Context(), deadline)
			defer cancel()
			run(ctx, nil, "")
		}
		return
	}
	for mode, want := range map[string]string{"empty": "invalid command package", "option": "invalid command package", "cancel": "context deadline exceeded"} {
		cmd := exec.CommandContext(t.Context(), os.Args[executableSlot], "-test.run=^TestE2ERejectsInvalidInputsAndCancellation$")
		cmd.Env = append(os.Environ(), key+"="+mode)
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), want) {
			t.Fatalf("%s: %v %s", mode, err, out)
		}
	}
}

const executableSlot = 0 // Defined position of the executable name in os.Args.
