package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/amalpotra/agentply/internal/source"
)

func runCache(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "clean" {
		fmt.Fprintln(stderr, "ply cache: the only subcommand is clean: ply cache clean [--all] [--dry-run]")
		return ExitUsage
	}
	fset := flag.NewFlagSet("cache clean", flag.ContinueOnError)
	fset.SetOutput(stderr)
	all := fset.Bool("all", false, "remove the whole cache, not only commits unused for 30 days")
	dryRun := fset.Bool("dry-run", false, "show what would be removed without removing it")
	if fset.Parse(args[1:]) != nil || fset.NArg() > 0 {
		return ExitUsage
	}
	dir, err := source.DefaultDir()
	if err != nil {
		fmt.Fprintf(stderr, "ply cache clean: %v\n", err)
		return ExitFail
	}
	before := time.Now().Add(-source.Unused)
	if *all {
		before = time.Now().Add(time.Hour)
	}
	removed, size, err := source.Clean(dir, before, *dryRun)
	verb := "removed"
	if *dryRun {
		verb = "would remove"
	}
	for _, r := range removed {
		fmt.Fprintf(stdout, "%s %s\n", verb, r)
	}
	if err != nil {
		fmt.Fprintf(stderr, "ply cache clean: %v\n", err)
		return ExitFail
	}
	if *all && !*dryRun {
		_ = os.RemoveAll(filepath.Join(dir, "trees"))
		_ = os.RemoveAll(filepath.Join(dir, "repos"))
	}
	if len(removed) == 0 {
		fmt.Fprintln(stdout, "nothing to remove")
		return ExitOK
	}
	fmt.Fprintf(stdout, "%s %.1f MB; repos whose skills or plugins came from these need ply sync, or ply run, before agents see them again\n", verb, float64(size)/1e6)
	return ExitOK
}
