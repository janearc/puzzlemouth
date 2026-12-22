// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package soleparser_test

import (
	"github.com/janearc/puzzlemouth/internal/soleparser"

	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestProductionToolRejectsSecondParser
//
//	tests: soleparser.Check
//	behaviour: a built tool refuses defined, set or parsed global flags and runs when there are none
//	ft:id=soleparser.check.production_tool_rejects_second_parser
//	ft:role=correctness
//	ft:inputs=fixture:testdata/consumer;temp-files;env;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestProductionToolRejectsSecondParser(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "probe.exe")
	if out, err := exec.Command("go", "build", "-o", exe, "./testdata/consumer").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	for mode, want := range map[string]string{"clean": "demo", "defined": "alien", "empty": `defines ""`, "set": "alien", "parsed": "was parsed"} {
		cmd := exec.Command(exe, "--help")
		cmd.Env = append(os.Environ(), "FIXTURE_PARSER="+mode)
		out, err := cmd.CombinedOutput()
		if (err == nil) != (mode == "clean") || !strings.Contains(string(out), want) {
			t.Errorf("%s: %s %v", mode, out, err)
		}
	}
}

// TestGoTestCanDispatchWithItsOwnFlags
//
//	tests: soleparser.Check
//	behaviour: a testing process passes despite the flags go test defines
//	ft:id=soleparser.check.go_test_can_dispatch_with_its_own_flags
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestGoTestCanDispatchWithItsOwnFlags(t *testing.T) {
	if err := soleparser.Check(testing.Testing()); err != nil {
		t.Fatal(err)
	}
}
