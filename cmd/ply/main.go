package main

import (
	"os"
	"runtime/debug"

	"github.com/amalpotra/agentply/internal/cli"
)

// version is set by release builds; other builds fall back to the module version Go records.
var version = ""

func main() {
	os.Exit(cli.Run(os.Args[1:], buildVersion(), os.Stdout, os.Stderr))
}

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
