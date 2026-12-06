package main

import (
	"flag"
	"os"

	"github.com/janearc/puzzlemouth/pzm"
)

func main() {
	switch os.Getenv("FIXTURE_PARSER") {
	case "defined":
		flag.String("alien", "", "")
	case "empty":
		flag.String("", "", "")
	case "set":
		flag.String("alien", "", "")
		_ = flag.Set("alien", "yes")
	case "parsed":
		_ = flag.CommandLine.Parse(nil)
	}
	os.Exit(pzm.NewTool("demo", "demo", pzm.BuildInfo{}).Run(os.Args[1:], os.Stdout, os.Stderr))
}
