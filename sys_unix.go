//go:build !windows

package main

import (
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
)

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
