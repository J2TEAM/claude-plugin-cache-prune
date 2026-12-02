package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

const vmBundleID = vmGroup + "/claudevm.bundle"

func newVMFixture(t *testing.T) (fixture, string) {
	t.Helper()
	f := newFixture(t)
	vmDir := filepath.Join(t.TempDir(), desktopAppDir, vmBundlesDir)
	writeFile(t, filepath.Join(vmDir, "claudevm.bundle", "rootfs.img"), "disk")
	writeFile(t, filepath.Join(vmDir, ".DS_Store"), "x")
	return f, vmDir
}

func scanWithVM(f fixture, vmDir string, includeVM bool) *ScanResult {
	return scanCache(ScanOptions{CacheDir: f.cache, InstalledFile: f.installed, VMDir: vmDir, IncludeVM: includeVM})
}

func TestScanVMBundle(t *testing.T) {
	f, vmDir := newVMFixture(t)
	e := byID(scanWithVM(f, vmDir, false))[vmBundleID]
	if e == nil {
		t.Fatal("VM bundle not listed")
	}
	if e.Status != StatusVM || !e.Deletable || e.Suggested {
		t.Errorf("got {%s deletable=%v suggested=%v}, want deletable and not suggested", e.Status, e.Deletable, e.Suggested)
	}
	if !byID(scanWithVM(f, vmDir, true))[vmBundleID].Suggested {
		t.Error("--include-vm should suggest the VM bundle")
	}
}

func TestSessionDataIsNotSuggested(t *testing.T) {
	f, vmDir := newVMFixture(t)
	writeFile(t, filepath.Join(vmDir, "claudevm.bundle", sessionDataFile), "work")
	e := byID(scanWithVM(f, vmDir, true))[vmBundleID]
	if !e.Deletable || e.Suggested {
		t.Errorf("bundle with %s: deletable=%v suggested=%v, want selectable but not suggested", sessionDataFile, e.Deletable, e.Suggested)
	}
}

func TestScanMissingVMDir(t *testing.T) {
	f := newFixture(t)
	scan := scanWithVM(f, filepath.Join(t.TempDir(), "absent"), true)
	if len(scan.Warnings) > 0 {
		t.Errorf("a missing vm_bundles dir must not warn: %v", scan.Warnings)
	}
	if byID(scan)[vmBundleID] != nil {
		t.Error("unexpected VM entry")
	}
}

func TestScanVMWithoutPluginCache(t *testing.T) {
	_, vmDir := newVMFixture(t)
	scan := scanCache(ScanOptions{CacheDir: filepath.Join(t.TempDir(), "none"), VMDir: vmDir})
	if byID(scan)[vmBundleID] == nil {
		t.Error("VM bundle should be listed even without a plugin cache")
	}
}

func TestRemoveVMBundle(t *testing.T) {
	f, vmDir := newVMFixture(t)
	e := byID(scanWithVM(f, vmDir, true))[vmBundleID]
	ctx := f.ctx()
	ctx.VMDir = vmDir
	if _, err := removeVersion(e, ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(e.Path); !os.IsNotExist(err) {
		t.Error("bundle still exists")
	}
	if _, err := os.Stat(e.Path + vmDeletingSuffix); !os.IsNotExist(err) {
		t.Error("moved-aside bundle still exists")
	}
	if _, err := os.Stat(vmDir); err != nil {
		t.Error("vm_bundles itself must be kept")
	}
}

func TestRemoveVMRefusesOutsideVMDir(t *testing.T) {
	f, vmDir := newVMFixture(t)
	e := byID(scanWithVM(f, vmDir, true))[vmBundleID]
	// Without VMDir in the context the bundle is outside every allowed root.
	if _, err := removeVersion(e, f.ctx()); err == nil {
		t.Error("expected refusal without a VM directory")
	}
	ctx := f.ctx()
	ctx.VMDir = t.TempDir()
	if _, err := removeVersion(e, ctx); err == nil {
		t.Error("expected refusal for a bundle outside the VM directory")
	}
	if _, err := os.Stat(e.Path); err != nil {
		t.Error("bundle was deleted")
	}
}

func TestRunningVMIsProtected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows relies on file locks instead")
	}
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("lsof not installed")
	}
	f, vmDir := newVMFixture(t)
	held, err := os.Open(filepath.Join(vmDir, "claudevm.bundle", "rootfs.img"))
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()

	e := byID(scanWithVM(f, vmDir, true))[vmBundleID]
	if e.Status != StatusInUse || e.Deletable || e.Suggested {
		t.Fatalf("got {%s deletable=%v suggested=%v}, want in-use and protected", e.Status, e.Deletable, e.Suggested)
	}
	ctx := f.ctx()
	ctx.VMDir = vmDir
	if _, err := removeVersion(e, ctx); err == nil {
		t.Error("expected refusal while the bundle is open")
	}
}
