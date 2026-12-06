package soleparser_test

import (
	"github.com/janearc/puzzlemouth/internal/soleparser"

	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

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

func TestGoTestCanDispatchWithItsOwnFlags(t *testing.T) {
	if err := soleparser.Check(testing.Testing()); err != nil {
		t.Fatal(err)
	}
}
