package main

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"
)

var useColor bool

func paint(open, close string) func(string) string {
	return func(s string) string {
		if !useColor {
			return s
		}
		return "\x1b[" + open + "m" + s + "\x1b[" + close + "m"
	}
}

var (
	bold    = paint("1", "22")
	dim     = paint("2", "22")
	inverse = paint("7", "27")
	strike  = paint("9", "29")
	red     = paint("31", "39")
	green   = paint("32", "39")
	yellow  = paint("33", "39")
	magenta = paint("35", "39")
	cyan    = paint("36", "39")
	gray    = paint("90", "39")
)

var units = []string{"B", "KB", "MB", "GB", "TB"}

// formatBytes uses decimal units, matching what macOS Finder shows.
func formatBytes(n int64) string {
	value := float64(n)
	unit := 0
	for value >= 1000 && unit < len(units)-1 {
		value /= 1000
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}

func formatAge(t time.Time) string {
	minutes := math.Max(0, math.Round(time.Since(t).Minutes()))
	if minutes < 60 {
		return fmt.Sprintf("%.0fm", minutes)
	}
	hours := math.Round(minutes / 60)
	if hours < 48 {
		return fmt.Sprintf("%.0fh", hours)
	}
	return fmt.Sprintf("%.0fd", math.Round(hours/24))
}

var statusLabel = map[Status]string{
	StatusActive:      "installed",
	StatusInUse:       "in use",
	StatusOld:         "old",
	StatusUninstalled: "not installed",
	StatusTemp:        "temp",
	StatusVM:          "Desktop VM",
	StatusDeleted:     "deleted",
}

func describe(e *Entry) string {
	parts := []string{statusLabel[e.Status]}
	if e.Status == StatusActive && len(e.InUsePIDs) > 0 {
		parts = append(parts, "in use")
	}
	if e.OrphanedAt != nil && e.Status != StatusDeleted {
		parts = append(parts, "orphaned "+formatAge(*e.OrphanedAt)+" ago")
	}
	if e.Note != "" {
		parts = append(parts, e.Note)
	}
	return strings.Join(parts, " · ")
}

func colorFor(e *Entry) func(string) string {
	switch e.Status {
	case StatusActive:
		return green
	case StatusInUse:
		return magenta
	case StatusUninstalled:
		return cyan
	case StatusDeleted:
		return func(s string) string { return dim(strike(s)) }
	default:
		if e.Deletable {
			return yellow
		}
		return gray
	}
}

func versionLabel(e *Entry) string {
	if e.Version == "" {
		return "—"
	}
	return safe(e.Version)
}

// truncate cuts s to width terminal cells (one cell per rune).
func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= width {
		return s
	}
	runes := []rune(s)
	return string(runes[:width-1]) + "…"
}

// fitANSI cuts s to width visible cells, keeping escape sequences intact.
func fitANSI(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if utf8.RuneCountInString(stripANSI(s)) <= width {
		return s
	}
	var b strings.Builder
	visible := 0
	for i := 0; i < len(s) && visible < width-1; {
		if n := escLen(s[i:]); n > 0 {
			b.WriteString(s[i : i+n])
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		b.WriteRune(r)
		visible++
		i += size
	}
	b.WriteString("…")
	if useColor {
		b.WriteString("\x1b[0m")
	}
	return b.String()
}

// escLen returns the length of a CSI escape sequence at the start of s, or 0.
func escLen(s string) int {
	if len(s) < 2 || s[0] != 0x1b || s[1] != '[' {
		return 0
	}
	j := 2
	for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
		j++
	}
	return min(j+1, len(s))
}

func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if n := escLen(s[i:]); n > 0 {
			i += n
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		b.WriteRune(r)
		i += size
	}
	return b.String()
}

// safe replaces control characters (C0, DEL, C1) with U+FFFD so names read
// from disk can't inject terminal escape sequences.
func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			return '\uFFFD'
		}
		return r
	}, s)
}

func padRight(s string, width int) string {
	if n := utf8.RuneCountInString(s); n < width {
		return s + strings.Repeat(" ", width-n)
	}
	return s
}

func padLeft(s string, width int) string {
	if n := utf8.RuneCountInString(s); n < width {
		return strings.Repeat(" ", width-n) + s
	}
	return s
}

func entryLine(e *Entry) string {
	return padRight(truncate(versionLabel(e), versionCol), versionCol) + " " +
		padLeft(formatBytes(e.Size), sizeCol) + "  " + describe(e)
}

const (
	versionCol = 14
	sizeCol    = 9
)

func sumSize(entries []*Entry) int64 {
	var n int64
	for _, e := range entries {
		n += e.Size
	}
	return n
}
