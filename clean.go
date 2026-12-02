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
	VMDir         string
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
	rootDir, rootName := ctx.CacheDir, "plugin cache"
	if e.isVM() {
		rootDir, rootName = ctx.VMDir, "VM bundle directory"
	}
	root, err := filepath.EvalSymlinks(rootDir)
	if rootDir == "" || err != nil {
		return 0, errors.New(rootName + " not found")
	}
	if normPath(target) == normPath(root) || !strings.HasPrefix(normPath(target), normPath(root)+string(filepath.Separator)) {
		return 0, errors.New("outside the " + rootName + ", refused")
	}

	if e.isVM() {
		if pids := openPIDs(target); len(pids) > 0 && !ctx.Force {
			return 0, fmt.Errorf("VM running (pid %v), skipped", pids)
		}
	} else if e.Status != StatusTemp {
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

	if e.isVM() {
		// Move the bundle aside in one step first, so a failure never leaves a
		// half-deleted bundle. On Windows the rename fails while the VM holds a
		// file in it, which stands in for the open-file check.
		moved := target + vmDeletingSuffix
		if err := os.Rename(target, moved); err != nil {
			return 0, fmt.Errorf("could not move the bundle aside (is the VM running?): %w", err)
		}
		target = moved
	}
	if err := removeAll(target); err != nil {
		return 0, err
	}
	if e.Status != StatusTemp && !e.isVM() {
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
