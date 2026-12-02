package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// Temp clone dirs younger than this may still be in progress, so they are locked.
	staleTempAge = time.Hour
	tempPrefix   = "temp_"
	inUseDir     = ".in_use"
	orphanedFile = ".orphaned_at"
	tempGroup    = "(temp)"
)

type Status string

const (
	StatusActive      Status = "active"
	StatusInUse       Status = "in-use"
	StatusOld         Status = "old"
	StatusUninstalled Status = "uninstalled"
	StatusTemp        Status = "temp"
	StatusVM          Status = "vm"
	StatusDeleted     Status = "deleted"
)

type Entry struct {
	ID          string     `json:"id"`
	Marketplace string     `json:"marketplace"`
	Plugin      string     `json:"plugin"`
	Version     string     `json:"version"`
	Path        string     `json:"path"`
	Size        int64      `json:"size"`
	ModTime     time.Time  `json:"modTime"`
	Status      Status     `json:"status"`
	OrphanedAt  *time.Time `json:"orphanedAt"`
	InUsePIDs   []int      `json:"inUsePids"`
	// Deletable: the user may select it at all.
	Deletable bool `json:"deletable"`
	// Suggested: pre-selected in the list and deleted by --yes.
	Suggested bool   `json:"suggested"`
	Note      string `json:"note"`
}

type Group struct {
	Key         string   `json:"key"`
	Marketplace string   `json:"marketplace"`
	Plugin      string   `json:"plugin"`
	Installed   bool     `json:"installed"`
	Versions    []*Entry `json:"versions"`
}

func (g *Group) Title() string {
	if g.single() {
		return safe(g.Marketplace + " " + g.Plugin)
	}
	return safe(g.Key)
}

// single reports whether the group is one directory (a temp clone or a VM
// bundle) rather than a plugin with versions.
func (g *Group) single() bool { return g.Marketplace == tempGroup || g.Marketplace == vmGroup }

type ScanOptions struct {
	CacheDir           string
	InstalledFile      string
	VMDir              string
	IncludeUninstalled bool
	IncludeVM          bool
	Force              bool
}

type ScanResult struct {
	CacheDir string   `json:"cacheDir"`
	VMDir    string   `json:"vmDir,omitempty"`
	Groups   []*Group `json:"groups"`
	Warnings []string `json:"warnings"`
}

func (r *ScanResult) Entries() []*Entry {
	var all []*Entry
	for _, g := range r.Groups {
		all = append(all, g.Versions...)
	}
	return all
}

// resolvePaths returns the cache dir and installed_plugins.json path.
func resolvePaths(cacheOverride string) (cacheDir, installedFile string, err error) {
	if cacheOverride != "" {
		cacheDir, err = filepath.Abs(cacheOverride)
	} else {
		configDir := os.Getenv("CLAUDE_CONFIG_DIR")
		if configDir == "" {
			home, homeErr := os.UserHomeDir()
			if homeErr != nil {
				return "", "", homeErr
			}
			configDir = filepath.Join(home, ".claude")
		}
		cacheDir = filepath.Join(configDir, "plugins", "cache")
	}
	return cacheDir, filepath.Join(filepath.Dir(cacheDir), "installed_plugins.json"), err
}

func listDirs(path string) []string {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	return names
}

// dirSize returns disk usage in bytes without following symlinks.
func dirSize(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if info, infoErr := d.Info(); infoErr == nil {
			total += diskUsage(info)
		}
		return nil
	})
	return total
}

// loadActivePaths returns the normalized install paths listed in
// installed_plugins.json, or nil when the file can't be read.
func loadActivePaths(installedFile string) map[string]bool {
	raw, err := os.ReadFile(installedFile)
	if err != nil {
		return nil
	}
	var file struct {
		Plugins map[string]json.RawMessage `json:"plugins"`
	}
	if json.Unmarshal(raw, &file) != nil {
		return nil
	}
	paths := map[string]bool{}
	for _, recordsRaw := range file.Plugins {
		var records []struct {
			InstallPath string `json:"installPath"`
		}
		if json.Unmarshal(recordsRaw, &records) != nil {
			continue
		}
		for _, r := range records {
			if r.InstallPath != "" {
				paths[normPath(r.InstallPath)] = true
			}
		}
	}
	return paths
}

// liveLockPIDs returns PIDs of live Claude Code processes holding a lock in <version>/.in_use/.
func liveLockPIDs(versionPath string) []int {
	lockDir := filepath.Join(versionPath, inUseDir)
	entries, err := os.ReadDir(lockDir)
	if err != nil {
		return nil
	}
	var pids []int
	for _, e := range entries {
		pid, _ := strconv.Atoi(e.Name())
		if raw, readErr := os.ReadFile(filepath.Join(lockDir, e.Name())); readErr == nil {
			var lock struct {
				PID int `json:"pid"`
			}
			if json.Unmarshal(raw, &lock) == nil && lock.PID > 0 {
				pid = lock.PID
			}
		}
		if pid > 0 && isAlive(pid) {
			pids = append(pids, pid)
		}
	}
	return pids
}

func readOrphanedAt(versionPath string) *time.Time {
	raw, err := os.ReadFile(filepath.Join(versionPath, orphanedFile))
	if err != nil {
		return nil
	}
	ms, err := strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	if err != nil {
		return nil
	}
	t := time.UnixMilli(ms)
	return &t
}

var semverRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+.*)?$`)

type semver struct {
	parts  [3]int
	pre    string
	hasPre bool
}

func parseSemver(v string) (semver, bool) {
	m := semverRe.FindStringSubmatch(v)
	if m == nil {
		return semver{}, false
	}
	var s semver
	for i := range 3 {
		s.parts[i], _ = strconv.Atoi(m[i+1])
	}
	s.pre, s.hasPre = m[4], m[4] != ""
	return s, true
}

// comparePre orders semver pre-release strings, returning >0 when a is newer.
func comparePre(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		na, errA := strconv.Atoi(pa[i])
		nb, errB := strconv.Atoi(pb[i])
		switch {
		case errA == nil && errB == nil && na != nb:
			return na - nb
		case errA == nil && errB != nil:
			return -1
		case errA != nil && errB == nil:
			return 1
		case pa[i] != pb[i]:
			return strings.Compare(pa[i], pb[i])
		}
	}
	return len(pa) - len(pb)
}

// compareSemver returns >0 when a is newer than b, <0 when older, 0 when equal.
func compareSemver(a, b semver) int {
	for i := range 3 {
		if a.parts[i] != b.parts[i] {
			return a.parts[i] - b.parts[i]
		}
	}
	switch {
	case !a.hasPre && !b.hasPre:
		return 0
	case !a.hasPre:
		return 1
	case !b.hasPre:
		return -1
	}
	return comparePre(a.pre, b.pre)
}

// newerThan reports whether a should sort before b (newest first): semver
// when both parse, otherwise most recently modified.
func newerThan(a, b *Entry) bool {
	sa, okA := parseSemver(a.Version)
	sb, okB := parseSemver(b.Version)
	if !okA || !okB {
		return a.ModTime.After(b.ModTime)
	}
	return compareSemver(sa, sb) > 0
}

func readEntry(marketplace, plugin, version, path string) (*Entry, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	return &Entry{
		ID:          marketplace + "/" + plugin + "/" + version,
		Marketplace: marketplace,
		Plugin:      plugin,
		Version:     version,
		Path:        path,
		Size:        dirSize(path),
		ModTime:     info.ModTime(),
		Status:      StatusOld,
		OrphanedAt:  readOrphanedAt(path),
		InUsePIDs:   liveLockPIDs(path),
	}, nil
}

func classify(g *Group, active map[string]bool, opts ScanOptions) {
	sort.SliceStable(g.Versions, func(i, j int) bool { return newerThan(g.Versions[i], g.Versions[j]) })
	for i, e := range g.Versions {
		newest := i == 0
		switch {
		case active == nil && newest:
			e.Status = StatusActive
			e.Note = "newest (installed_plugins.json unreadable)"
		case active[normPath(e.Path)]:
			e.Status = StatusActive
		case !g.Installed && newest:
			e.Status = StatusUninstalled
		default:
			e.Status = StatusOld
		}

		switch {
		case e.Status == StatusActive:
			e.Deletable = false
		case len(e.InUsePIDs) > 0 && !opts.Force:
			e.Deletable = false
			e.Status = StatusInUse
		default:
			e.Deletable = true
			e.Suggested = e.Status == StatusOld || (e.Status == StatusUninstalled && opts.IncludeUninstalled)
		}
	}
}

func scanTemp(cacheDir, name string) (*Group, error) {
	e, err := readEntry(tempGroup, name, "", filepath.Join(cacheDir, name))
	if err != nil {
		return nil, err
	}
	e.ID = tempGroup + "/" + name
	e.Status = StatusTemp
	fresh := time.Since(e.ModTime) < staleTempAge
	e.Deletable, e.Suggested = !fresh, !fresh
	e.Note = "leftover temp clone"
	if fresh {
		e.Note = "recent, may be in progress"
	}
	return &Group{Key: e.ID, Marketplace: tempGroup, Plugin: name, Versions: []*Entry{e}}, nil
}

func scanPlugin(cacheDir, marketplace, plugin string, active map[string]bool, opts ScanOptions) *Group {
	pluginDir := filepath.Join(cacheDir, marketplace, plugin)
	g := &Group{Key: marketplace + "/" + plugin, Marketplace: marketplace, Plugin: plugin}
	for _, v := range listDirs(pluginDir) {
		if e, err := readEntry(marketplace, plugin, v, filepath.Join(pluginDir, v)); err == nil {
			g.Versions = append(g.Versions, e)
			if active[normPath(e.Path)] {
				g.Installed = true
			}
		}
	}
	classify(g, active, opts)
	return g
}

func scanCache(opts ScanOptions) *ScanResult {
	result := &ScanResult{CacheDir: opts.CacheDir, VMDir: opts.VMDir}
	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	add := func(g *Group) {
		mu.Lock()
		defer mu.Unlock()
		if len(g.Versions) > 0 {
			result.Groups = append(result.Groups, g)
		}
	}
	wg.Go(func() {
		for _, g := range scanVM(opts.VMDir, opts) {
			add(g)
		}
	})

	var tops []string
	active := map[string]bool{}
	if info, err := os.Stat(opts.CacheDir); err != nil || !info.IsDir() {
		result.Warnings = append(result.Warnings, "cache directory not found: "+opts.CacheDir)
	} else {
		tops = listDirs(opts.CacheDir)
		if active = loadActivePaths(opts.InstalledFile); active == nil {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("could not read %s; keeping the newest version of every plugin", opts.InstalledFile))
		}
	}
	for _, top := range tops {
		if strings.HasPrefix(top, tempPrefix) {
			wg.Go(func() {
				if g, err := scanTemp(opts.CacheDir, top); err == nil {
					add(g)
				}
			})
			continue
		}
		for _, plugin := range listDirs(filepath.Join(opts.CacheDir, top)) {
			wg.Go(func() { add(scanPlugin(opts.CacheDir, top, plugin, active, opts)) })
		}
	}
	wg.Wait()

	reclaimable := func(g *Group) int64 {
		var n int64
		for _, e := range g.Versions {
			if e.Suggested {
				n += e.Size
			}
		}
		return n
	}
	sort.Slice(result.Groups, func(i, j int) bool {
		ri, rj := reclaimable(result.Groups[i]), reclaimable(result.Groups[j])
		if ri != rj {
			return ri > rj
		}
		return result.Groups[i].Key < result.Groups[j].Key
	})
	return result
}
