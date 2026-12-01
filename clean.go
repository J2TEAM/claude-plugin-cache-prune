package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type CleanContext struct {
	CacheDir      string
	InstalledFile string
	Force         bool
}

// removeVersion deletes one cached version after re-checking, at delete time,
// that it is inside the cache, not the installed version and not held by a
// live session. It returns the bytes freed.
func removeVersion(e *Entry, ctx CleanContext) (int64, error) {
	target, err := filepath.EvalSymlinks(e.Path)
	if err != nil {
		return 0, errors.New("path no longer exists")
	}
	root, err := filepath.EvalSymlinks(ctx.CacheDir)
	if err != nil {
		return 0, errors.New("cache directory not found")
	}
	if normPath(target) == normPath(root) || !strings.HasPrefix(normPath(target), normPath(root)+string(filepath.Separator)) {
		return 0, errors.New("outside the plugin cache, refused")
	}

	if e.Status != StatusTemp {
		active := loadActivePaths(ctx.InstalledFile)
		if active == nil {
			return 0, errors.New("installed_plugins.json unreadable, refused")
		}
		if active[normPath(e.Path)] || active[normPath(target)] {
			return 0, errors.New("became the installed version, skipped")
		}
	}
	if pids := liveLockPIDs(e.Path); len(pids) > 0 && !ctx.Force {
		return 0, fmt.Errorf("in use by pid %v, skipped", pids)
	}

	if err := removeAll(target); err != nil {
		return 0, err
	}
	if e.Status != StatusTemp {
		removeIfEmpty(filepath.Dir(target))
	}
	e.Status = StatusDeleted
	e.Deletable = false
	e.Suggested = false
	return e.Size, nil
}

// removeAll retries after making entries writable, for read-only files
// (such as git objects) that block deletion on Windows.
func removeAll(path string) error {
	if os.RemoveAll(path) == nil {
		return nil
	}
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		mode := os.FileMode(0o600)
		if d.IsDir() {
			mode = 0o700
		}
		_ = os.Chmod(p, mode)
		return nil
	})
	return os.RemoveAll(path)
}

func removeIfEmpty(dir string) {
	if entries, err := os.ReadDir(dir); err == nil && len(entries) == 0 {
		_ = os.Remove(dir)
	}
}
