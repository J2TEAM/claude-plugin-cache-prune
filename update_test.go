package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		latest, current string
		want            bool
	}{
		{"v0.1.2", "v0.1.1", true},
		{"v0.2.0", "v0.1.9", true},
		{"v1.0.0", "v1.0.0-rc.1", true},
		{"v0.1.1", "v0.1.1", false},
		{"v0.1.0", "v0.1.1", false},
		{"v0.1.1", "dev", false},
		{"", "v0.1.1", false},
	}
	for _, c := range cases {
		if got := isNewer(c.latest, c.current); got != c.want {
			t.Errorf("isNewer(%q, %q) = %v, want %v", c.latest, c.current, got, c.want)
		}
	}
}

func TestChecksumFor(t *testing.T) {
	sums := []byte("aaa  tool-linux-amd64\nBBB *tool-darwin-arm64\n")
	if got, err := checksumFor(sums, "tool-darwin-arm64"); err != nil || got != "bbb" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := checksumFor(sums, "tool-windows-amd64.exe"); err == nil {
		t.Fatal("expected an error for a missing asset")
	}
}

// fakeGitHub serves /releases/latest and the release assets for tag.
func fakeGitHub(t *testing.T, tag string, bin []byte, sum string) {
	t.Helper()
	repo := "/" + defaultRepo
	mux := http.NewServeMux()
	mux.HandleFunc(repo+"/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, repo+"/releases/tag/"+tag, http.StatusFound)
	})
	mux.HandleFunc(repo+"/releases/download/"+tag+"/checksums.txt", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(sum + "  " + assetName() + "\n"))
	})
	mux.HandleFunc(repo+"/releases/download/"+tag+"/"+assetName(), func(w http.ResponseWriter, _ *http.Request) {
		w.Write(bin)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	prev := githubBase
	githubBase = srv.URL
	t.Cleanup(func() { githubBase = prev })
	t.Setenv(repoEnv, "")
}

func TestFetchLatestAndRelease(t *testing.T) {
	bin := []byte("new binary")
	sum := sha256.Sum256(bin)
	fakeGitHub(t, "v9.9.9", bin, hex.EncodeToString(sum[:]))
	ctx := context.Background()

	tag, err := fetchLatestTag(ctx)
	if err != nil || tag != "v9.9.9" {
		t.Fatalf("fetchLatestTag = %q, %v", tag, err)
	}
	got, err := fetchRelease(ctx, tag)
	if err != nil || string(got) != string(bin) {
		t.Fatalf("fetchRelease = %q, %v", got, err)
	}
}

func TestFetchReleaseRejectsBadChecksum(t *testing.T) {
	fakeGitHub(t, "v9.9.9", []byte("tampered"), strings.Repeat("0", 64))
	if _, err := fetchRelease(context.Background(), "v9.9.9"); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("want a checksum error, got %v", err)
	}
}

func TestReplaceExecutable(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(exe, []byte("old"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := replaceExecutable(exe, []byte("new")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil || string(data) != "new" {
		t.Fatalf("content = %q, %v", data, err)
	}
	if runtime.GOOS != "windows" {
		if info, _ := os.Stat(exe); info.Mode().Perm() != 0o750 {
			t.Fatalf("mode = %v, want 0750", info.Mode().Perm())
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(exe))
	if runtime.GOOS != "windows" && len(entries) != 1 {
		t.Fatalf("leftover files: %v", entries)
	}
}

func TestUpdateCheckEnabled(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}
	none := env(nil)
	if !updateCheckEnabled(none, true, "v0.1.1") {
		t.Fatal("release build on a terminal should check")
	}
	if updateCheckEnabled(none, false, "v0.1.1") {
		t.Fatal("no check without a terminal (cron, pipes)")
	}
	if updateCheckEnabled(none, true, devVersion) {
		t.Fatal("no check for source builds")
	}
	for _, k := range []string{noCheckEnv, "NO_UPDATE_NOTIFIER", "CI"} {
		if updateCheckEnabled(env(map[string]string{k: "1"}), true, "v0.1.1") {
			t.Fatalf("%s should turn the check off", k)
		}
	}
}

func TestStateRoundTrip(t *testing.T) {
	file := filepath.Join(t.TempDir(), "sub", stateFileName)
	if st := loadState(file); !st.CheckedAt.IsZero() || st.Latest != "" {
		t.Fatalf("missing file should give zero state, got %+v", st)
	}
	want := updateState{CheckedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Latest: "v0.1.2"}
	saveState(file, want)
	if got := loadState(file); !got.CheckedAt.Equal(want.CheckedAt) || got.Latest != want.Latest {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestNoticeBoxAligned(t *testing.T) {
	useColor = true
	t.Cleanup(func() { useColor = false })
	lines := strings.Split(stripANSI(noticeBox("v0.1.1", "v0.1.2")), "\n")
	if len(lines) != 4 || !strings.Contains(lines[1], "v0.1.1 → v0.1.2") {
		t.Fatalf("unexpected box:\n%s", strings.Join(lines, "\n"))
	}
	width := len([]rune(lines[0]))
	for _, l := range lines {
		if len([]rune(l)) != width {
			t.Fatalf("ragged box:\n%s", strings.Join(lines, "\n"))
		}
	}
}

func TestIsHomebrewPath(t *testing.T) {
	cases := map[string]bool{
		"/opt/homebrew/Cellar/claude-plugin-cache-prune/0.1.3/bin/claude-plugin-cache-prune":              true,
		"/usr/local/Cellar/claude-plugin-cache-prune/0.1.3/bin/claude-plugin-cache-prune":                 true,
		"/home/linuxbrew/.linuxbrew/Cellar/claude-plugin-cache-prune/0.1.3/bin/claude-plugin-cache-prune": true,
		"/Users/me/.local/bin/claude-plugin-cache-prune":                                                  false,
		"/opt/homebrew/Cellar/other-tool/1.0/bin/claude-plugin-cache-prune":                               false,
	}
	for exe, want := range cases {
		if got := isHomebrewPath(exe); got != want {
			t.Errorf("isHomebrewPath(%q) = %v, want %v", exe, got, want)
		}
	}
}
