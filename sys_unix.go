//go:build !windows

package main

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const lsofTimeout = 10 * time.Second

func isAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// diskUsage returns allocated blocks, which is what deleting the file frees.
func diskUsage(info fs.FileInfo) int64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int64(st.Blocks) * 512
	}
	return info.Size()
}

// openPIDs returns the processes holding a file open under dir, such as the
// running Cowork VM. It relies on lsof and returns nil where lsof is missing.
func openPIDs(dir string) []int {
	lsof, err := exec.LookPath("lsof")
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), lsofTimeout)
	defer cancel()
	// -n -P skip host and port lookups; -w drops warnings. lsof exits 1 when
	// nothing is open, so only the output matters.
	out, _ := exec.CommandContext(ctx, lsof, "-t", "-n", "-P", "-w", "+D", dir).Output()
	var pids []int
	for _, field := range strings.Fields(string(out)) {
		if pid, convErr := strconv.Atoi(field); convErr == nil && pid > 0 {
			pids = append(pids, pid)
		}
	}
	return pids
}

func normPath(p string) string { return filepath.Clean(p) }

func enableVT() bool { return true }

func watchResize() <-chan struct{} {
	out := make(chan struct{}, 1)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGWINCH)
	go func() {
		for range sig {
			select {
			case out <- struct{}{}:
			default:
			}
		}
	}()
	return out
}
