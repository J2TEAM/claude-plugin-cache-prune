package main

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"
)

const (
	headerLines   = 3
	footerLines   = 2
	defaultWidth  = 80
	defaultHeight = 24
	minListHeight = 1

	escSeq      = "\x1b["
	enterScreen = escSeq + "?1049h" + escSeq + "?25l"
	leaveScreen = escSeq + "?25h" + escSeq + "?1049l"
	cursorHome  = escSeq + "H"
	clearLine   = escSeq + "K"
	clearDown   = escSeq + "J"
)

// row is a plugin header when entry is nil, otherwise one version.
type row struct {
	group *Group
	entry *Entry
}

type tui struct {
	scan       *ScanResult
	ctx        CleanContext
	entries    []*Entry
	rows       []row
	cursor     int
	scroll     int
	selected   map[string]bool
	message    string
	confirming []*Entry
	freed      int64
	deleted    int
	keys       chan string
}

func newTUI(scan *ScanResult, ctx CleanContext) *tui {
	t := &tui{scan: scan, ctx: ctx, entries: scan.Entries(), selected: map[string]bool{}}
	for _, g := range scan.Groups {
		t.rows = append(t.rows, row{group: g})
		for _, e := range g.Versions {
			t.rows = append(t.rows, row{group: g, entry: e})
		}
	}
	for _, e := range t.entries {
		if e.Suggested {
			t.selected[e.ID] = true
		}
	}
	t.message = safe(strings.Join(scan.Warnings, " "))
	// rows[0] is always a group header; start on its first version.
	t.moveCursor(1)
	return t
}

func termSize() (int, int) {
	w, h, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 || h <= 0 {
		return defaultWidth, defaultHeight
	}
	return w, h
}

func (t *tui) listHeight() int {
	_, h := termSize()
	return max(minListHeight, h-headerLines-footerLines)
}

func (t *tui) selectedEntries() []*Entry {
	var out []*Entry
	for _, e := range t.entries {
		if t.selected[e.ID] && e.Deletable {
			out = append(out, e)
		}
	}
	return out
}

func (t *tui) renderRow(r row, index, width int) string {
	if r.entry == nil {
		extra := ""
		if r.group.Marketplace != tempGroup {
			extra = gray(fmt.Sprintf("  %d version(s)", len(r.group.Versions)))
		}
		return " " + bold(truncate(r.group.Title(), width-20)) + extra
	}
	e := r.entry
	isCursor := index == t.cursor
	box := " - "
	switch {
	case e.Deletable && t.selected[e.ID]:
		box = "[x]"
	case e.Deletable:
		box = "[ ]"
	case e.Status == StatusDeleted:
		box = " ✓ "
	}
	pointer := " "
	if isCursor {
		pointer = "❯"
	}
	line := truncate("  "+pointer+" "+box+" "+entryLine(e), width-1)
	if isCursor {
		return inverse(colorFor(e)(line))
	}
	return colorFor(e)(line)
}

func (t *tui) render() {
	width, _ := termSize()
	height := t.listHeight()
	if t.cursor < t.scroll {
		t.scroll = t.cursor
	}
	if t.cursor >= t.scroll+height {
		t.scroll = t.cursor - height + 1
	}
	// Keep the group header visible when the cursor is on its first version.
	if t.scroll > 0 && t.cursor == t.scroll && t.rows[t.cursor-1].entry == nil {
		t.scroll--
	}

	var live, suggested []*Entry
	for _, e := range t.entries {
		if e.Status != StatusDeleted {
			live = append(live, e)
			if e.Suggested {
				suggested = append(suggested, e)
			}
		}
	}
	sel := t.selectedEntries()
	rule := gray(" " + strings.Repeat("─", max(0, width-2)))
	summary := fmt.Sprintf(" Total %s · reclaimable %s · selected %s (%s)",
		bold(formatBytes(sumSize(live))), yellow(formatBytes(sumSize(suggested))),
		bold(fmt.Sprint(len(sel))), formatBytes(sumSize(sel)))
	if t.freed > 0 {
		summary += " · freed " + green(formatBytes(t.freed))
	}
	lines := []string{" " + bold("Claude plugin cache prune") + "  " + gray(truncate(safe(t.scan.CacheDir), width-32)), fitANSI(summary, width-1), rule}

	for i := t.scroll; i < t.scroll+height; i++ {
		if i < len(t.rows) {
			lines = append(lines, t.renderRow(t.rows[i], i, width))
		} else {
			lines = append(lines, "")
		}
	}

	status := gray(" ↑↓/jk move · space select · a select old · n none · enter/d delete · q quit")
	switch {
	case t.confirming != nil:
		status = red(fmt.Sprintf(" Delete %d version(s), %s? [y/N]", len(t.confirming), formatBytes(sumSize(t.confirming))))
	case t.message != "":
		status = " " + t.message
	}
	lines = append(lines, rule, fitANSI(status, width-1))

	var b strings.Builder
	b.WriteString(cursorHome)
	for i, l := range lines {
		if i > 0 {
			b.WriteString("\r\n")
		}
		b.WriteString(l)
		b.WriteString(clearLine)
	}
	b.WriteString(clearDown)
	_, _ = os.Stdout.WriteString(b.String())
}

func (t *tui) moveCursor(delta int) {
	step := 1
	if delta < 0 {
		step, delta = -1, -delta
	}
	next := t.cursor
	for ; delta > 0; delta-- {
		candidate := next + step
		for candidate >= 0 && candidate < len(t.rows) && t.rows[candidate].entry == nil {
			candidate += step
		}
		if candidate < 0 || candidate >= len(t.rows) {
			break
		}
		next = candidate
	}
	t.cursor = next
}

func (t *tui) cursorEntry() *Entry {
	if t.cursor < len(t.rows) {
		return t.rows[t.cursor].entry
	}
	return nil
}

// interrupted drains pending keys and reports whether Ctrl-C was among them.
func (t *tui) interrupted() bool {
	for {
		select {
		case k, ok := <-t.keys:
			if !ok || k == "ctrl-c" {
				return true
			}
		default:
			return false
		}
	}
}

func (t *tui) deleteEntries(targets []*Entry) {
	var failures []string
	for i, e := range targets {
		if t.interrupted() {
			t.message = yellow(fmt.Sprintf("Stopped after %d of %d. Freed %s in total.", i, len(targets), formatBytes(t.freed)))
			return
		}
		t.message = yellow(fmt.Sprintf("Deleting %d/%d: %s", i+1, len(targets), safe(e.ID)))
		t.render()
		freed, err := removeVersion(e, t.ctx)
		if err != nil {
			failures = append(failures, safe(e.ID+": "+err.Error()))
			continue
		}
		t.freed += freed
		t.deleted++
		delete(t.selected, e.ID)
	}
	if len(failures) > 0 {
		t.message = red("Failed: " + strings.Join(failures, "; "))
	} else {
		t.message = green(fmt.Sprintf("Deleted %d version(s). Freed %s in total.", len(targets), formatBytes(t.freed)))
	}
	// Drop keys pressed while deleting.
	t.interrupted()
}

// handle applies one key and reports whether to quit.
func (t *tui) handle(key string) bool {
	if key == "ctrl-c" {
		return true
	}
	if t.confirming != nil {
		targets := t.confirming
		t.confirming = nil
		if key == "y" || key == "Y" {
			t.deleteEntries(targets)
		} else {
			t.message = "Cancelled."
		}
		return false
	}

	t.message = ""
	page := t.listHeight() - 1
	switch key {
	case "q", "escape":
		return true
	case "up", "k":
		t.moveCursor(-1)
	case "down", "j":
		t.moveCursor(1)
	case "pageup":
		t.moveCursor(-page)
	case "pagedown":
		t.moveCursor(page)
	case "home", "g":
		t.moveCursor(-len(t.rows))
	case "end", "G":
		t.moveCursor(len(t.rows))
	case "space":
		e := t.cursorEntry()
		if e == nil {
			break
		}
		switch {
		case e.Status == StatusDeleted:
			t.message = "Already deleted."
		case !e.Deletable:
			t.message = fmt.Sprintf("%s is protected (%s).", safe(e.ID), describe(e))
		case t.selected[e.ID]:
			delete(t.selected, e.ID)
		default:
			t.selected[e.ID] = true
		}
		t.moveCursor(1)
	case "a":
		for _, e := range t.entries {
			if e.Suggested && e.Deletable {
				t.selected[e.ID] = true
			}
		}
	case "n":
		clear(t.selected)
	case "d", "enter":
		targets := t.selectedEntries()
		if e := t.cursorEntry(); len(targets) == 0 && e != nil && e.Deletable {
			targets = []*Entry{e}
		}
		if len(targets) == 0 {
			t.message = "Nothing selected."
		} else {
			t.confirming = targets
		}
	}
	return false
}

var csiKeys = map[string]string{
	"A": "up", "B": "down", "C": "right", "D": "left",
	"H": "home", "1~": "home", "7~": "home",
	"F": "end", "4~": "end", "8~": "end",
	"5~": "pageup", "6~": "pagedown",
}

// parseKeys turns raw terminal input into key names.
func parseKeys(b []byte) []string {
	var keys []string
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c == 0x1b && i+1 < len(b) && (b[i+1] == '[' || b[i+1] == 'O'):
			j := i + 2
			for j < len(b) && (b[j] < 0x40 || b[j] > 0x7e) {
				j++
			}
			if j >= len(b) {
				// Sequence cut off at the end of the read: drop it rather than
				// report Escape, which would quit.
				return keys
			}
			if name, ok := csiKeys[string(b[i+2:j+1])]; ok {
				keys = append(keys, name)
			}
			i = j + 1
		case c == 0x1b:
			keys = append(keys, "escape")
			i++
		case c == 0x03:
			keys = append(keys, "ctrl-c")
			i++
		case c == '\r' || c == '\n':
			keys = append(keys, "enter")
			i++
			if c == '\r' && i < len(b) && b[i] == '\n' {
				i++ // CRLF is one Enter
			}
		case c == ' ':
			keys = append(keys, "space")
			i++
		default:
			r, size := utf8.DecodeRune(b[i:])
			keys = append(keys, string(r))
			i += size
		}
	}
	return keys
}

// runTUI shows the interactive list and returns bytes freed and versions deleted.
func runTUI(scan *ScanResult, ctx CleanContext) (int64, int, error) {
	fd := int(os.Stdin.Fd())
	state, err := term.MakeRaw(fd)
	if err != nil {
		return 0, 0, err
	}
	_, _ = os.Stdout.WriteString(enterScreen)
	defer func() {
		_, _ = os.Stdout.WriteString(leaveScreen)
		_ = term.Restore(fd, state)
	}()

	t := newTUI(scan, ctx)
	t.keys = make(chan string, 64)
	go func() {
		buf := make([]byte, 256)
		for {
			n, readErr := os.Stdin.Read(buf)
			if readErr != nil {
				close(t.keys)
				return
			}
			for _, k := range parseKeys(buf[:n]) {
				t.keys <- k
			}
		}
	}()
	resize := watchResize()

	t.render()
	for {
		select {
		case key, ok := <-t.keys:
			if !ok || t.handle(key) {
				return t.freed, t.deleted, nil
			}
		case <-resize:
		}
		t.render()
	}
}
