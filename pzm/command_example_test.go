package pzm_test

import (
	"fmt"
	"os"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

func Example_command() {
	facts := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
		verb.ThisMachine, verb.NoOne, verb.Light)
	tool := pzm.NewTool("hi", "greets someone", pzm.BuildInfo{})
	hello := pzm.NewCommand("hello", "says hello", "# Hello", "Example_command", facts, greetName)
	name := pzm.Word("NAME")
	tool.Declare(hello.WithArguments(name))
	tool.Run([]string{"hello", "Ada"}, os.Stdout, os.Stderr)
	// Output: hello Ada
}

func greetName(call pzm.Call) error {
	_, err := fmt.Fprintln(call.Out(), "hello", call.Words("NAME")[firstWord])
	return err
}
