//go:build windows

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/term"
)

const (
	stillActive      = 259
	resizePollPeriod = 300 * time.Millisecond
)

func isAlive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return err == windows.ERROR_ACCESS_DENIED
	}
	defer windows.CloseHandle(h)
	var code uint32
	if windows.GetExitCodeProcess(h, &code) != nil {
		return true
	}
	return code == stillActive
}

// openPIDs returns nil: Windows refuses to delete a file another process has
// open, so removing a running VM's bundle fails on its own.
func openPIDs(string) []int { return nil }

func diskUsage(info fs.FileInfo) int64 { return info.Size() }

// normPath compares paths case-insensitively, as NTFS does.
func normPath(p string) string { return strings.ToLower(filepath.Clean(p)) }

// enableVT turns on ANSI escape handling for older Windows consoles.
func enableVT() bool {
	h := windows.Handle(os.Stdout.Fd())
	var mode uint32
	if windows.GetConsoleMode(h, &mode) != nil {
		return false
	}
	return windows.SetConsoleMode(h, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING|windows.ENABLE_PROCESSED_OUTPUT) == nil
}

// watchResize polls, since Windows has no SIGWINCH.
func watchResize() <-chan struct{} {
	out := make(chan struct{}, 1)
	go func() {
		fd := int(os.Stdout.Fd())
		w, h, _ := term.GetSize(fd)
		for range time.Tick(resizePollPeriod) {
			nw, nh, err := term.GetSize(fd)
			if err != nil || (nw == w && nh == h) {
				continue
			}
			w, h = nw, nh
			select {
			case out <- struct{}{}:
			default:
			}
		}
	}()
	return out
}
