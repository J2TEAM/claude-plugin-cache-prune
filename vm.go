package main

import (
	"os"
	"path/filepath"
	"strings"
)

const (
	// vmGroup marks entries for Claude Desktop's local VM bundles, which Cowork
	// uses for sessions that run on this machine. New Cowork tasks run in the
	// cloud, and users report Claude Desktop downloading the bundle again when a
	// local session needs it.
	vmGroup       = "(Claude Desktop VM)"
	desktopAppDir = "Claude"
	vmBundlesDir  = "vm_bundles"
	// sessionDataFile may hold work from local Cowork sessions, so a bundle
	// that has one is never suggested.
	sessionDataFile = "sessiondata.img"
	// vmDeletingSuffix names a bundle moved aside right before deletion. It
	// stays visible, so a deletion that fails half way is listed next time.
	vmDeletingSuffix = ".deleting"
)

// defaultVMDir returns Claude Desktop's vm_bundles directory: under
// ~/Library/Application Support on macOS, %AppData% on Windows and
// $XDG_CONFIG_HOME (or ~/.config) elsewhere.
func defaultVMDir() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(configDir, desktopAppDir, vmBundlesDir)
}

func (e *Entry) isVM() bool { return e.Marketplace == vmGroup }

// scanVM returns one group per bundle in vmDir. A missing directory is not an
// error: most machines never ran a local Cowork session.
func scanVM(vmDir string, opts ScanOptions) []*Group {
	if vmDir == "" {
		return nil
	}
	var groups []*Group
	for _, name := range listDirs(vmDir) {
		e, err := readEntry(vmGroup, name, "", filepath.Join(vmDir, name))
		if err != nil {
			continue
		}
		e.ID = vmGroup + "/" + name
		e.InUsePIDs = openPIDs(e.Path)
		e.Status = StatusVM
		e.Note = "only needed for local Cowork sessions"
		_, statErr := os.Stat(filepath.Join(e.Path, sessionDataFile))
		hasSessionData := statErr == nil
		if hasSessionData {
			e.Note = "has " + sessionDataFile + ", may hold local session work"
		}
		if strings.HasSuffix(name, vmDeletingSuffix) {
			e.Note = "left over from an unfinished delete"
		}
		if len(e.InUsePIDs) > 0 && !opts.Force {
			e.Status = StatusInUse
			e.Note = "VM is running"
		} else {
			e.Deletable = true
			e.Suggested = opts.IncludeVM && !hasSessionData
		}
		groups = append(groups, &Group{Key: e.ID, Marketplace: vmGroup, Plugin: name, Versions: []*Entry{e}})
	}
	return groups
}
