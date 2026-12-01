package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	cache     string
	installed string
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()
	f := fixture{cache: filepath.Join(root, "plugins", "cache"), installed: filepath.Join(root, "plugins", "installed_plugins.json")}
	for _, v := range []string{"mkt/alpha/1.0.0", "mkt/alpha/1.2.0", "mkt/alpha/1.10.0", "mkt/beta/2.0.0", "mkt/beta/2.1.0", "mkt/gone/0.1.0", "mkt/gone/0.2.0", "temp_old.clone", "temp_new.clone"} {
		writeFile(t, filepath.Join(f.cache, v, "file"), "data")
	}
	// beta 2.0.0 is held by a live process (this test).
	pid := os.Getpid()
	writeFile(t, filepath.Join(f.cache, "mkt/beta/2.0.0", inUseDir, fmt.Sprint(pid)), fmt.Sprintf(`{"pid":%d}`, pid))
	old := time.Now().Add(-2 * staleTempAge)
	if err := os.Chtimes(filepath.Join(f.cache, "temp_old.clone"), old, old); err != nil {
		t.Fatal(err)
	}
	installed := map[string]any{"version": 2, "plugins": map[string]any{
		"alpha@mkt": []map[string]string{{"installPath": filepath.Join(f.cache, "mkt/alpha/1.10.0")}},
		"beta@mkt":  []map[string]string{{"installPath": filepath.Join(f.cache, "mkt/beta/2.1.0")}},
	}}
	raw, _ := json.Marshal(installed)
	writeFile(t, f.installed, string(raw))
	return f
}

func (f fixture) scan(includeUninstalled bool) *ScanResult {
	return scanCache(ScanOptions{CacheDir: f.cache, InstalledFile: f.installed, IncludeUninstalled: includeUninstalled})
}

func (f fixture) ctx() CleanContext {
	return CleanContext{CacheDir: f.cache, InstalledFile: f.installed}
}

func byID(scan *ScanResult) map[string]*Entry {
	m := map[string]*Entry{}
	for _, e := range scan.Entries() {
		m[e.ID] = e
	}
	return m
}

func TestClassify(t *testing.T) {
	f := newFixture(t)
	got := byID(f.scan(false))
	want := map[string]struct {
		status    Status
		suggested bool
		deletable bool
	}{
		"mkt/alpha/1.10.0":      {StatusActive, false, false},
		"mkt/alpha/1.2.0":       {StatusOld, true, true},
		"mkt/alpha/1.0.0":       {StatusOld, true, true},
		"mkt/beta/2.1.0":        {StatusActive, false, false},
		"mkt/beta/2.0.0":        {StatusInUse, false, false},
		"mkt/gone/0.2.0":        {StatusUninstalled, false, true},
		"mkt/gone/0.1.0":        {StatusOld, true, true},
		"(temp)/temp_old.clone": {StatusTemp, true, true},
		"(temp)/temp_new.clone": {StatusTemp, false, false},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d", len(got), len(want))
	}
	for id, w := range want {
		e := got[id]
		if e == nil {
			t.Errorf("%s missing", id)
			continue
		}
		if e.Status != w.status || e.Suggested != w.suggested || e.Deletable != w.deletable {
			t.Errorf("%s = {%s suggested=%v deletable=%v}, want %+v", id, e.Status, e.Suggested, e.Deletable, w)
		}
	}
	if !byID(f.scan(true))["mkt/gone/0.2.0"].Suggested {
		t.Error("--include-uninstalled should suggest the last version of an uninstalled plugin")
	}
}

func TestSemverOrder(t *testing.T) {
	versions := []string{"1.2.0", "1.10.0", "1.10.0-beta.2", "1.10.0-beta.10", "1.0.0"}
	g := &Group{Installed: true}
	for _, v := range versions {
		g.Versions = append(g.Versions, &Entry{Version: v})
	}
	classify(g, map[string]bool{}, ScanOptions{})
	var got []string
	for _, e := range g.Versions {
		got = append(got, e.Version)
	}
	want := []string{"1.10.0", "1.10.0-beta.10", "1.10.0-beta.2", "1.2.0", "1.0.0"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestRemoveOldVersion(t *testing.T) {
	f := newFixture(t)
	e := byID(f.scan(false))["mkt/alpha/1.0.0"]
	if _, err := removeVersion(e, f.ctx()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(e.Path); !os.IsNotExist(err) {
		t.Error("version dir still exists")
	}
	if e.Status != StatusDeleted {
		t.Errorf("status = %s, want deleted", e.Status)
	}
}

func TestRemoveDropsEmptyPluginDir(t *testing.T) {
	f := newFixture(t)
	entries := byID(f.scan(true))
	for _, id := range []string{"mkt/gone/0.1.0", "mkt/gone/0.2.0"} {
		if _, err := removeVersion(entries[id], f.ctx()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(f.cache, "mkt/gone")); !os.IsNotExist(err) {
		t.Error("empty plugin dir should be removed")
	}
}

func TestRemoveRefusesProtected(t *testing.T) {
	f := newFixture(t)
	entries := byID(f.scan(false))
	for _, id := range []string{"mkt/alpha/1.10.0", "mkt/beta/2.0.0"} {
		if _, err := removeVersion(entries[id], f.ctx()); err == nil {
			t.Errorf("%s: expected refusal", id)
		}
		if _, err := os.Stat(entries[id].Path); err != nil {
			t.Errorf("%s was deleted", id)
		}
	}
}

func TestRemoveRefusesOutsideCache(t *testing.T) {
	f := newFixture(t)
	outside := t.TempDir()
	e := &Entry{ID: "x", Path: outside, Status: StatusOld}
	if _, err := removeVersion(e, f.ctx()); err == nil {
		t.Error("expected refusal for a path outside the cache")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Error("outside dir was deleted")
	}
}

func TestRemoveRefusesWhenInstalledFileUnreadable(t *testing.T) {
	f := newFixture(t)
	e := byID(f.scan(false))["mkt/alpha/1.0.0"]
	if err := os.Remove(f.installed); err != nil {
		t.Fatal(err)
	}
	if _, err := removeVersion(e, f.ctx()); err == nil {
		t.Error("expected refusal without installed_plugins.json")
	}
}

func TestUnreadableInstalledKeepsNewest(t *testing.T) {
	f := newFixture(t)
	writeFile(t, f.installed, "{not json")
	scan := f.scan(true)
	if len(scan.Warnings) == 0 {
		t.Error("expected a warning")
	}
	got := byID(scan)
	if got["mkt/gone/0.2.0"].Deletable || got["mkt/alpha/1.10.0"].Deletable {
		t.Error("newest versions must be protected when installed_plugins.json is unreadable")
	}
}

func TestParseKeys(t *testing.T) {
	got := parseKeys([]byte("\x1b[A\x1b[B jq\r\x1b[5~\x1bOH\x03\x1b"))
	want := []string{"up", "down", "space", "j", "q", "enter", "pageup", "home", "ctrl-c", "escape"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseKeys = %v, want %v", got, want)
	}
}

func TestFormatBytes(t *testing.T) {
	cases := map[int64]string{0: "0 B", 999: "999 B", 1000: "1.0 KB", 2_400_000: "2.4 MB", 356_200_000: "356.2 MB"}
	for in, want := range cases {
		if got := formatBytes(in); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestParseKeysEdgeCases(t *testing.T) {
	cases := map[string][]string{
		"\x1b[":   nil,       // cut-off sequence must not quit
		"j\x1b[1": {"j"},     // partial CSI dropped
		"\r\n":    {"enter"}, // CRLF is one Enter
		"\r\r":    {"enter", "enter"},
	}
	for in, want := range cases {
		if got := parseKeys([]byte(in)); !reflect.DeepEqual(got, want) {
			t.Errorf("parseKeys(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestFitANSI(t *testing.T) {
	useColor = true
	defer func() { useColor = false }()
	colored := "ab" + red("cdef") + "gh"
	if got := fitANSI(colored, 20); got != colored {
		t.Errorf("short line changed: %q", got)
	}
	got := fitANSI(colored, 5)
	if v := stripANSI(got); v != "abcd…" {
		t.Errorf("visible = %q, want %q", v, "abcd…")
	}
}

func TestSafeStripsControlChars(t *testing.T) {
	got := safe("evil\x1b]52;c;aGk=\x07\x9bname")
	for _, r := range got {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			t.Fatalf("control char %U survived in %q", r, got)
		}
	}
	if safe("plugin-1.2.0 ✓") != "plugin-1.2.0 ✓" {
		t.Error("printable text must be unchanged")
	}
}

func TestEscapeInDirNameIsNotPrinted(t *testing.T) {
	f := newFixture(t)
	writeFile(t, filepath.Join(f.cache, "mkt", "alpha", "9.9.9\x1b[2J", "file"), "x")
	for _, e := range f.scan(false).Entries() {
		if line := entryLine(e); strings.ContainsRune(line, 0x1b) {
			t.Fatalf("escape char reached output: %q", line)
		}
	}
}

func TestPickVersion(t *testing.T) {
	cases := []struct{ ldflags, module, want string }{
		{"v1.2.0", "v1.1.0", "v1.2.0"},   // release build wins
		{devVersion, "v0.1.0", "v0.1.0"}, // go install module@v0.1.0
		{devVersion, "(devel)", devVersion},
		{devVersion, "", devVersion},
	}
	for _, c := range cases {
		if got := pickVersion(c.ldflags, c.module); got != c.want {
			t.Errorf("pickVersion(%q, %q) = %q, want %q", c.ldflags, c.module, got, c.want)
		}
	}
}
