package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"time"

	"golang.org/x/term"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = devVersion

const devVersion = "dev"

// pickVersion prefers the ldflags version, then the module version Go records
// (the tag for `go install module@vX.Y.Z`, a VCS pseudo-version for a build in
// a git checkout). Builds without either report "(devel)" and keep "dev".
func pickVersion(ldflags, moduleVersion string) string {
	if ldflags != devVersion || moduleVersion == "" || moduleVersion == "(devel)" {
		return ldflags
	}
	return moduleVersion
}

func currentVersion() string {
	moduleVersion := ""
	if info, ok := debug.ReadBuildInfo(); ok {
		moduleVersion = info.Main.Version
	}
	return pickVersion(version, moduleVersion)
}

const usage = `claude-plugin-cache-prune: find and delete duplicate Claude Code plugin versions

Usage: claude-plugin-cache-prune [options]

With no options it opens an interactive list (like npkill).

Commands
  update [--check]           Update to the latest release (--check: only report it)

Options
  -l, --dry-run              List versions and what would be deleted, delete nothing
  -y, --yes                  Delete every suggested version without asking
  -u, --include-uninstalled  Also suggest the last version of plugins that are no longer installed
  -m, --include-vm           Also suggest Claude Desktop's local Cowork VM bundle (vm_bundles)
  -f, --force                Allow deleting versions held by a running Claude Code session or VM
  -d, --dir <path>           Cache directory (default: $CLAUDE_CONFIG_DIR or ~/.claude, + /plugins/cache)
      --json                 Print the scan as JSON
  -v, --version              Print the version
  -h, --help                 Show this help

Never deleted: the version listed in installed_plugins.json.

Claude Desktop's VM bundle is listed too (macOS: ~/Library/Application Support/
Claude/vm_bundles). Cowork now runs tasks in the cloud by default, so the
bundle is only needed for local sessions; it can be selected in the list, and
--yes deletes it only with --include-vm.

In a terminal it checks GitHub for a newer release at most once a day and says
so after the command; never in CI or without a terminal (cron). Set
CLAUDE_PLUGIN_CACHE_PRUNE_NO_UPDATE_CHECK=1 or NO_UPDATE_NOTIFIER=1 to turn it off.`

type options struct {
	dryRun, yes, includeUninstalled, includeVM, force, jsonOut, showVersion bool
	dir                                                                     string
}

func parseFlags(args []string) (options, error) {
	var o options
	fs := flag.NewFlagSet("claude-plugin-cache-prune", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	boolFlag := func(target *bool, names ...string) {
		for _, n := range names {
			fs.BoolVar(target, n, false, "")
		}
	}
	boolFlag(&o.dryRun, "l", "dry-run")
	boolFlag(&o.yes, "y", "yes")
	boolFlag(&o.includeUninstalled, "u", "include-uninstalled")
	boolFlag(&o.includeVM, "m", "include-vm")
	boolFlag(&o.force, "f", "force")
	boolFlag(&o.jsonOut, "json")
	boolFlag(&o.showVersion, "v", "version")
	fs.StringVar(&o.dir, "d", "", "")
	fs.StringVar(&o.dir, "dir", "", "")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return o, nil
}

func printList(scan *ScanResult) {
	fmt.Printf("%s %s\n", bold("Plugin cache:"), safe(scan.CacheDir))
	if scan.VMDir != "" {
		fmt.Printf("%s %s\n", bold("Desktop VM:  "), safe(scan.VMDir))
	}
	fmt.Println()
	for _, g := range scan.Groups {
		fmt.Println(bold(g.Title()))
		for _, e := range g.Versions {
			mark := ""
			if e.Suggested {
				mark = red("  ✗ delete")
			}
			fmt.Println(colorFor(e)("  "+entryLine(e)) + mark)
		}
	}
	entries := scan.Entries()
	var suggested []*Entry
	for _, e := range entries {
		if e.Suggested {
			suggested = append(suggested, e)
		}
	}
	fmt.Printf("\nTotal %s in %d version(s). Reclaimable: %s in %d version(s).\n",
		bold(formatBytes(sumSize(entries))), len(entries), yellow(formatBytes(sumSize(suggested))), len(suggested))
}

func deleteSuggested(scan *ScanResult, ctx CleanContext) int {
	var freed int64
	failed, attempted := 0, 0
	for _, e := range scan.Entries() {
		if !e.Suggested {
			continue
		}
		attempted++
		n, err := removeVersion(e, ctx)
		if err != nil {
			failed++
			fmt.Printf("%s %s: %v\n", red("skipped"), safe(e.ID), safe(err.Error()))
			continue
		}
		freed += n
		fmt.Printf("%s %s (%s)\n", green("deleted"), safe(e.ID), formatBytes(n))
	}
	if attempted == 0 {
		fmt.Println("Nothing to delete.")
		return 0
	}
	fmt.Printf("\nFreed %s.", bold(formatBytes(freed)))
	if failed > 0 {
		fmt.Printf(" %d skipped.", failed)
	}
	fmt.Println()
	if failed > 0 {
		return 1
	}
	return 0
}

func run(args []string) int {
	removeStaleBinary()
	// The TUI needs escape sequences even without colour, so VT is enabled first.
	vt := term.IsTerminal(int(os.Stdout.Fd())) && enableVT()
	useColor = vt && os.Getenv("NO_COLOR") == ""

	if len(args) > 0 && args[0] == "update" {
		return runUpdate(args[1:])
	}
	opts, err := parseFlags(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Println(usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n\n%s\n", err, usage)
		return 2
	}
	if opts.showVersion {
		fmt.Println(currentVersion())
		return 0
	}

	var notifier *updateNotifier
	if !opts.jsonOut {
		notifier = startUpdateCheck(time.Now())
	}
	code := prune(opts, vt && term.IsTerminal(int(os.Stdin.Fd())))
	notifier.show()
	return code
}

func prune(opts options, interactive bool) int {
	cacheDir, installedFile, err := resolvePaths(opts.dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, red(safe(err.Error())))
		return 1
	}
	vmDir := defaultVMDir()
	scan := scanCache(ScanOptions{
		CacheDir:           cacheDir,
		InstalledFile:      installedFile,
		VMDir:              vmDir,
		IncludeUninstalled: opts.includeUninstalled,
		IncludeVM:          opts.includeVM,
		Force:              opts.force,
	})
	ctx := CleanContext{CacheDir: cacheDir, InstalledFile: installedFile, VMDir: vmDir, Force: opts.force}

	if opts.jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(scan); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	for _, w := range scan.Warnings {
		fmt.Fprintln(os.Stderr, yellow("warning: "+safe(w)))
	}
	if len(scan.Groups) == 0 {
		if len(scan.Warnings) > 0 {
			return 1
		}
		fmt.Println("Plugin cache is empty.")
		return 0
	}

	if opts.yes {
		return deleteSuggested(scan, ctx)
	}
	if opts.dryRun || !interactive {
		printList(scan)
		if !opts.dryRun {
			fmt.Println(gray("Not a terminal: listing only. Use --yes to delete."))
		}
		return 0
	}

	freed, deleted, err := runTUI(scan, ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, red(safe(err.Error())))
		return 1
	}
	if deleted > 0 {
		fmt.Printf("Deleted %d version(s), freed %s.\n", deleted, formatBytes(freed))
	} else {
		fmt.Println("Nothing deleted.")
	}
	return 0
}

func main() {
	os.Exit(run(os.Args[1:]))
}
