package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
)

const (
	appName     = "claude-plugin-cache-prune"
	defaultRepo = "J2TEAM/claude-plugin-cache-prune"
	// repoEnv points updates at a fork, like the install scripts do.
	repoEnv = "CLAUDE_PLUGIN_CACHE_PRUNE_REPO"
	// noCheckEnv turns off the background check for a newer release.
	noCheckEnv = "CLAUDE_PLUGIN_CACHE_PRUNE_NO_UPDATE_CHECK"

	checkInterval   = 24 * time.Hour
	checkTimeout    = 3 * time.Second
	noticeWait      = time.Second
	updateTimeout   = 2 * time.Minute
	maxDownloadSize = 64 << 20
	stateFileName   = "update-check.json"
)

// githubBase is a variable so tests can point it at a local server.
var githubBase = "https://github.com"

func releaseRepo() string {
	if r := strings.TrimSpace(os.Getenv(repoEnv)); r != "" {
		return r
	}
	return defaultRepo
}

func modulePath() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Path != "" {
		return info.Main.Path
	}
	return "github.com/" + defaultRepo
}

// isNewer reports whether release tag latest is newer than current.
// Unparseable versions never count as newer.
func isNewer(latest, current string) bool {
	l, okL := parseSemver(latest)
	c, okC := parseSemver(current)
	return okL && okC && compareSemver(l, c) > 0
}

func newRequest(ctx context.Context, method, rawURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", appName+"/"+currentVersion())
	return req, nil
}

// fetchLatestTag reads the tag that /releases/latest redirects to. Unlike the
// REST API this needs no token and has no per-hour rate limit.
func fetchLatestTag(ctx context.Context) (string, error) {
	req, err := newRequest(ctx, http.MethodHead, githubBase+"/"+releaseRepo()+"/releases/latest")
	if err != nil {
		return "", err
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if resp.StatusCode < 300 || resp.StatusCode > 399 || loc == "" {
		return "", fmt.Errorf("no release found (HTTP %d)", resp.StatusCode)
	}
	u, err := url.Parse(loc)
	if err != nil {
		return "", err
	}
	tag := path.Base(u.Path)
	if _, ok := parseSemver(tag); !ok {
		return "", fmt.Errorf("unexpected latest release %q", tag)
	}
	return tag, nil
}

func download(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := newRequest(ctx, http.MethodGet, rawURL)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: HTTP %d", rawURL, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDownloadSize {
		return nil, fmt.Errorf("download %s: larger than %d MB", rawURL, maxDownloadSize>>20)
	}
	return data, nil
}

func assetName() string {
	name := appName + "-" + runtime.GOOS + "-" + runtime.GOARCH
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// checksumFor finds name in a sha256sum-style file ("<hex>  <name>").
func checksumFor(sums []byte, name string) (string, error) {
	for line := range strings.Lines(string(sums)) {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return strings.ToLower(f[0]), nil
		}
	}
	return "", fmt.Errorf("no checksum for %s", name)
}

// fetchRelease downloads this platform's binary for tag and verifies it
// against the release's checksums.txt.
func fetchRelease(ctx context.Context, tag string) ([]byte, error) {
	base := githubBase + "/" + releaseRepo() + "/releases/download/" + url.PathEscape(tag) + "/"
	sums, err := download(ctx, base+"checksums.txt")
	if err != nil {
		return nil, err
	}
	want, err := checksumFor(sums, assetName())
	if err != nil {
		return nil, err
	}
	bin, err := download(ctx, base+assetName())
	if err != nil {
		return nil, err
	}
	got := sha256.Sum256(bin)
	if hex.EncodeToString(got[:]) != want {
		return nil, fmt.Errorf("checksum mismatch for %s", assetName())
	}
	return bin, nil
}

// replaceExecutable swaps exe for data, keeping its permissions. Windows
// can't overwrite a running .exe but can rename it, so the old copy is moved
// aside and removed on the next run (removeStaleBinary).
func replaceExecutable(exe string, data []byte) error {
	mode := fs.FileMode(0o755)
	if info, err := os.Stat(exe); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(exe), "."+filepath.Base(exe)+".new-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmpName, mode)
	}
	if err != nil {
		os.Remove(tmpName)
		return err
	}
	if runtime.GOOS != "windows" {
		if err := os.Rename(tmpName, exe); err != nil {
			os.Remove(tmpName)
			return err
		}
		return nil
	}
	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, exe); err != nil {
		os.Rename(old, exe)
		os.Remove(tmpName)
		return err
	}
	return nil
}

// brewUpgradeCmd is how a Homebrew install updates; Homebrew owns the binary,
// so update must not replace it in place.
const brewUpgradeCmd = "brew upgrade " + appName

// isHomebrewPath reports whether exe sits in a Homebrew Cellar.
func isHomebrewPath(exe string) bool {
	return strings.Contains(filepath.ToSlash(exe), "/Cellar/"+appName+"/")
}

func installedWithHomebrew() bool {
	exe, err := executablePath()
	return err == nil && isHomebrewPath(exe)
}

// upgradeCommand is the command the user should run to update this copy.
func upgradeCommand() string {
	if installedWithHomebrew() {
		return brewUpgradeCmd
	}
	return appName + " update"
}

func executablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// removeStaleBinary deletes the copy a Windows update moved aside.
func removeStaleBinary() {
	if runtime.GOOS != "windows" {
		return
	}
	if exe, err := executablePath(); err == nil {
		os.Remove(exe + ".old")
	}
}

const updateUsage = `Usage: claude-plugin-cache-prune update [--check]

Downloads the latest release from GitHub, verifies its SHA-256 checksum and
replaces this binary.

Options
  -c, --check  Only report whether a newer version exists`

func runUpdate(args []string) int {
	fset := flag.NewFlagSet(appName+" update", flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	var checkOnly bool
	fset.BoolVar(&checkOnly, "c", false, "")
	fset.BoolVar(&checkOnly, "check", false, "")
	if err := fset.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Println(updateUsage)
			return 0
		}
		fmt.Fprintf(os.Stderr, "%v\n\n%s\n", err, updateUsage)
		return 2
	}
	if fset.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "unexpected argument %q\n\n%s\n", fset.Arg(0), updateUsage)
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), updateTimeout)
	defer cancel()
	current := currentVersion()
	latest, err := fetchLatestTag(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, red("Could not check for updates: "+safe(err.Error())))
		return 1
	}
	if file, err := stateFilePath(); err == nil {
		saveState(file, updateState{CheckedAt: time.Now(), Latest: latest})
	}

	// Release binaries carry their version from -ldflags; anything else was
	// built from source and is updated the same way it was built.
	if version == devVersion {
		fmt.Printf("Latest release: %s. This copy was built from source (%s); update it with:\n  go install %s@latest\n",
			latest, current, modulePath())
		if checkOnly {
			return 0
		}
		return 1
	}
	if !isNewer(latest, current) {
		fmt.Printf("Already up to date (%s).\n", current)
		return 0
	}
	if checkOnly {
		fmt.Printf("Update available: %s → %s. Run %s to update.\n", current, green(latest), cyan(upgradeCommand()))
		return 0
	}
	if installedWithHomebrew() {
		fmt.Printf("Update available: %s → %s. This copy was installed with Homebrew; update it with:\n  %s\n",
			current, green(latest), brewUpgradeCmd)
		return 1
	}

	exe, err := executablePath()
	if err != nil {
		fmt.Fprintln(os.Stderr, red("Cannot find this binary: "+safe(err.Error())))
		return 1
	}
	fmt.Printf("Downloading %s %s...\n", appName, latest)
	bin, err := fetchRelease(ctx, latest)
	if err != nil {
		fmt.Fprintln(os.Stderr, red("Update failed: "+safe(err.Error())))
		return 1
	}
	if err := replaceExecutable(exe, bin); err != nil {
		msg := "Update failed: " + safe(err.Error())
		if errors.Is(err, fs.ErrPermission) {
			msg += "\nNo permission to write " + safe(filepath.Dir(exe)) + ". Re-run with sudo, or reinstall with the install script."
		}
		fmt.Fprintln(os.Stderr, red(msg))
		return 1
	}
	fmt.Printf("Updated %s → %s.\n", current, green(latest))
	return 0
}

// Background check for a newer release, shown after the command like
// npm and pnpm do. At most one request per checkInterval.

type updateState struct {
	CheckedAt time.Time `json:"checkedAt"`
	Latest    string    `json:"latest,omitempty"`
}

func stateFilePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, appName, stateFileName), nil
}

func loadState(file string) updateState {
	var st updateState
	if data, err := os.ReadFile(file); err == nil {
		json.Unmarshal(data, &st)
	}
	return st
}

func saveState(file string, st updateState) {
	data, err := json.Marshal(st)
	if err != nil || os.MkdirAll(filepath.Dir(file), 0o755) != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), stateFileName+".*")
	if err != nil {
		return
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil || os.Rename(tmp.Name(), file) != nil {
		os.Remove(tmp.Name())
	}
}

// updateCheckEnabled: release builds only, on a terminal, outside CI, unless
// turned off with CLAUDE_PLUGIN_CACHE_PRUNE_NO_UPDATE_CHECK or NO_UPDATE_NOTIFIER.
func updateCheckEnabled(getenv func(string) string, onTerminal bool, ldflagsVersion string) bool {
	if ldflagsVersion == devVersion || !onTerminal {
		return false
	}
	for _, k := range []string{noCheckEnv, "NO_UPDATE_NOTIFIER", "CI"} {
		if getenv(k) != "" {
			return false
		}
	}
	return true
}

type updateNotifier struct {
	cached  string
	fetched string
	done    chan struct{}
}

// startUpdateCheck returns nil when the check is off. Otherwise it uses the
// last result and refreshes it in the background once it is older than
// checkInterval.
func startUpdateCheck(now time.Time) *updateNotifier {
	if !updateCheckEnabled(os.Getenv, term.IsTerminal(int(os.Stderr.Fd())), version) {
		return nil
	}
	file, err := stateFilePath()
	if err != nil {
		return nil
	}
	st := loadState(file)
	n := &updateNotifier{cached: st.Latest, done: make(chan struct{})}
	if now.Sub(st.CheckedAt) < checkInterval && !st.CheckedAt.After(now) {
		close(n.done)
		return n
	}
	// Record the attempt first, so a check cut short when the command exits
	// still waits a full interval before the next one.
	saveState(file, updateState{CheckedAt: now, Latest: st.Latest})
	go func() {
		defer close(n.done)
		ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
		defer cancel()
		if tag, err := fetchLatestTag(ctx); err == nil {
			n.fetched = tag
			saveState(file, updateState{CheckedAt: now, Latest: tag})
		}
	}()
	return n
}

// show prints the notice if a newer release is known, waiting briefly for a
// check still in flight.
func (n *updateNotifier) show() {
	if n == nil {
		return
	}
	latest := n.cached
	select {
	case <-n.done:
		if n.fetched != "" {
			latest = n.fetched
		}
	case <-time.After(noticeWait):
	}
	current := currentVersion()
	if isNewer(latest, current) {
		fmt.Fprint(os.Stderr, "\n"+noticeBox(current, latest)+"\n")
	}
}

func noticeBox(current, latest string) string {
	lines := []string{
		"Update available " + gray(current) + " → " + green(latest),
		"Run " + cyan(upgradeCommand()) + " to update",
	}
	width := 0
	for _, l := range lines {
		width = max(width, utf8.RuneCountInString(stripANSI(l)))
	}
	var b bytes.Buffer
	b.WriteString(yellow("╭"+strings.Repeat("─", width+4)+"╮") + "\n")
	for _, l := range lines {
		pad := strings.Repeat(" ", width-utf8.RuneCountInString(stripANSI(l)))
		b.WriteString(yellow("│") + "  " + l + pad + "  " + yellow("│") + "\n")
	}
	b.WriteString(yellow("╰" + strings.Repeat("─", width+4) + "╯"))
	return b.String()
}
