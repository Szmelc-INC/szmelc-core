package engine

import (
	"sort"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Szmelc-INC/ultimate-tui/internal/widget"
)

// command is one entry of the shared command registry. The F1 help overlay
// and the ":" command palette both read this one table, so a key, a label or
// a description can never drift between them.
//
//   - id is what the palette matches and Tab-completes (e.g. "split").
//   - action, when set, names the keybinding action the command runs; the
//     key column is derived from m.keys by reverse lookup, so a user rebind
//     shows up in both help and palette without touching this file.
//   - keys is a fixed key label for entries that are not keybindings at all
//     (arrows, Enter, Esc, mouse gestures).
//   - run executes the command from the palette; nil = help-only row.
type command struct {
	id     string
	group  string
	title  string
	desc   string
	action string
	keys   string
	run    func(m *Model) (tea.Model, tea.Cmd)
}

// Help/palette groups, in display order.
const (
	grpMove    = "Getting around"
	grpFind    = "Menus & panels"
	grpArrange = "Arrange panes"
	grpPane    = "Focused pane"
	grpMouse   = "Mouse"
	grpTUI     = "This TUI's own keys"
)

var groupOrder = []string{grpMove, grpFind, grpArrange, grpPane, grpMouse, grpTUI}

// act wraps a keybinding action as a palette run func.
func act(a string) func(m *Model) (tea.Model, tea.Cmd) {
	return func(m *Model) (tea.Model, tea.Cmd) { return m.runAction(a) }
}

// ctxRun runs a pane-menu action against the focused pane.
func ctxRun(a ctxAction) func(m *Model) (tea.Model, tea.Cmd) {
	return func(m *Model) (tea.Model, tea.Cmd) {
		m.ctxLeaf = m.focus
		return m.runContextAction(a)
	}
}

// commands returns the registry for the current state. It is rebuilt on
// every call (cheap — a few dozen structs) so process commands appear only
// when the focused widget supports them and the mod key is always current.
func (m *Model) commands() []command {
	mod := m.mod
	cmds := []command{
		// Getting around.
		{id: "", group: grpMove, keys: "↑ ↓ ← →", desc: "move focus to the pane in that direction"},
		{id: "focus-next", group: grpMove, action: actFocusNext, title: "Next pane", desc: "move focus to the next pane", run: act(actFocusNext)},
		{id: "focus-prev", group: grpMove, action: actFocusPrev, title: "Previous pane", desc: "move focus to the previous pane", run: act(actFocusPrev)},
		{id: "lock", group: grpMove, keys: "Enter", title: "Lock pane", desc: "lock into the pane: your keys now go to it", run: act(actLock)},
		{id: "", group: grpMove, keys: "Esc", desc: "unlock: arrows move focus again"},
		{id: "", group: grpMove, keys: "Esc Esc", desc: "send a real Esc to a locked shell or editor"},
		{id: "quit", group: grpMove, keys: "Ctrl+C", title: "Quit", desc: "quit (asks first); when locked: stop the pane's process", run: func(m *Model) (tea.Model, tea.Cmd) { return m.openConfirmQuit() }},

		// Menus & panels.
		{id: "help", group: grpFind, action: actHelp, keys: "?", title: "Help", desc: "this screen: every key, searchable with /", run: act(actHelp)},
		{id: "", group: grpFind, keys: ":", desc: "command palette: type to find any action"},
		{id: "controls", group: grpFind, action: actControl, title: "Control panel", desc: "this TUI's settings: theme, edit config", run: act(actControl)},
		{id: "settings", group: grpFind, keys: "F3", title: "Global settings", desc: "modifier key, status bar, run info", run: func(m *Model) (tea.Model, tea.Cmd) { m.openGlobalPanel(); return m, nil }},
		{id: "theme", group: grpFind, title: "Theme & style", desc: "pick colours and border style (live preview)", run: act(actSettings)},
		{id: "edit-config", group: grpFind, title: "Edit config", desc: "edit the whole config: layout, keybindings", run: func(m *Model) (tea.Model, tea.Cmd) {
			m.overlayReturn = ovNone
			m.openConfigEditor()
			return m, nil
		}},
		{id: "menu", group: grpFind, action: actContext, keys: "right-click", title: "Pane menu", desc: "stop · restart · refresh · split · close · edit", run: act(actContext)},

		// Arrange panes.
		{id: "resize-left", group: grpArrange, action: actResizeLeft, title: "Resize left", desc: "move the pane's edge left (grow, or shrink at the edge)", run: act(actResizeLeft)},
		{id: "resize-right", group: grpArrange, action: actResizeRight, title: "Resize right", desc: "move the pane's edge right (grow, or shrink at the edge)", run: act(actResizeRight)},
		{id: "resize-up", group: grpArrange, action: actResizeUp, title: "Resize up", desc: "move the pane's edge up (grow, or shrink at the edge)", run: act(actResizeUp)},
		{id: "resize-down", group: grpArrange, action: actResizeDown, title: "Resize down", desc: "move the pane's edge down (grow, or shrink at the edge)", run: act(actResizeDown)},
		{id: "swap-left", group: grpArrange, action: actSwapLeft, title: "Swap left", desc: "swap places with the pane on the left", run: act(actSwapLeft)},
		{id: "swap-right", group: grpArrange, action: actSwapRight, title: "Swap right", desc: "swap places with the pane on the right", run: act(actSwapRight)},
		{id: "swap-up", group: grpArrange, action: actSwapUp, title: "Swap up", desc: "swap places with the pane above", run: act(actSwapUp)},
		{id: "swap-down", group: grpArrange, action: actSwapDown, title: "Swap down", desc: "swap places with the pane below", run: act(actSwapDown)},
		{id: "flip-split", group: grpArrange, action: actFlipSplit, title: "Flip split", desc: "turn side-by-side into stacked and back", run: act(actFlipSplit)},
		{id: "split", group: grpArrange, title: "Split pane", desc: "divide the focused pane in two", run: ctxRun(ctxSplit)},
		{id: "new-pane", group: grpArrange, title: "New pane", desc: "add an empty pane next to the whole layout", run: ctxRun(ctxNew)},
	}
	if len(m.leaves) > 1 {
		cmds = append(cmds, command{id: "close-pane", group: grpArrange, title: "Close pane", desc: "remove the focused pane (asks first)", run: ctxRun(ctxClose)})
	}

	// Focused pane.
	cmds = append(cmds,
		command{id: "edit-pane", group: grpPane, title: "Edit pane", desc: "change type, title, content, command, size", run: ctxRun(ctxEdit)},
		command{id: "zoom-in", group: grpPane, action: actZoomIn, title: "Zoom in", desc: "bigger text in this pane (text panes)", run: act(actZoomIn)},
		command{id: "zoom-out", group: grpPane, action: actZoomOut, title: "Zoom out", desc: "smaller text in this pane", run: act(actZoomOut)},
		command{id: "zoom-reset", group: grpPane, action: actZoomReset, title: "Reset zoom", desc: "back to normal text size", run: act(actZoomReset)},
	)
	if m.focus >= 0 && m.focus < len(m.leaves) {
		w := m.leaves[m.focus].w
		if _, ok := w.(widget.Interrupter); ok {
			cmds = append(cmds, command{id: "stop", group: grpPane, title: "Stop process", desc: "kill the pane's running process (asks first)", run: ctxRun(ctxStop)})
		}
		if _, ok := w.(widget.Restarter); ok {
			cmds = append(cmds, command{id: "restart", group: grpPane, title: "Restart process", desc: "run the pane's command again", run: ctxRun(ctxRestart)})
		}
		if _, ok := w.(widget.Refresher); ok {
			cmds = append(cmds, command{id: "refresh", group: grpPane, title: "Refresh", desc: "redraw the pane without restarting it", run: ctxRun(ctxRefresh)})
		}
	}

	// Mouse (help-only).
	cmds = append(cmds,
		command{group: grpMouse, keys: "click", desc: "focus the pane under the cursor"},
		command{group: grpMouse, keys: "wheel", desc: "scroll the pane under the cursor"},
		command{group: grpMouse, keys: "right-click", desc: "pane menu (on the status bar: new pane)"},
		command{group: grpMouse, keys: mod + "+left-drag", desc: "drag a pane onto another to swap them"},
		command{group: grpMouse, keys: mod + "+right-drag", desc: "drag to resize the pane"},
	)

	// Jump to a pane by name — palette-only, one per pane.
	for i := range m.leaves {
		idx := i
		name := strings.TrimSpace(m.leafName(i))
		cmds = append(cmds, command{
			id: "go " + name, title: "Go to pane", desc: "focus “" + name + "”",
			run: func(m *Model) (tea.Model, tea.Cmd) {
				if idx < len(m.leaves) {
					m.focus = idx
					m.locked, m.pendingEsc = false, false
				}
				return m, nil
			},
		})
	}

	// The config's own bindings: listed once, under their own heading (the
	// built-in rows' key column leaves them out — see keyLabel), described by
	// the registry entry of the action they name when it is a known one, and
	// runnable from the ":" palette under their key (id = the expanded key).
	known := map[string]command{}
	for _, c := range cmds {
		if c.action != "" {
			known[c.action] = c
		}
	}
	known[actHelp] = command{title: "Help", desc: "show this help"}
	known[actQuit] = command{title: "Quit", desc: "quit immediately (no confirm)"}
	known[actSettings] = command{title: "Theme & style", desc: "pick colours and border style"}
	known[actLock] = command{title: "Lock pane", desc: "lock into the focused pane"}
	known[actUnlock] = command{title: "Unlock", desc: "release the focus lock"}
	tk := mapKeys(m.tuiKeys)
	sort.Strings(tk)
	for _, k := range tk {
		a := m.tuiKeys[k]
		key := expandMod(k, mod)
		title, desc := a, a
		if c, ok := known[a]; ok && c.desc != "" {
			title, desc = c.title, c.desc+"  ("+a+")"
		}
		cmds = append(cmds, command{id: key, group: grpTUI, keys: key, title: title, desc: desc, run: act(a)})
	}
	return cmds
}

// isTUIKey reports whether an (expanded) key is bound by the TUI config
// itself — those are listed under "This TUI's own keys", so keyLabel leaves
// them out of the built-in rows to keep each key in help exactly once.
func (m *Model) isTUIKey(key string) bool {
	for k := range m.tuiKeys {
		if expandMod(k, m.mod) == key {
			return true
		}
	}
	return false
}

// keyLabel is the key column for a command: its fixed keys label, plus every
// key currently bound to its action (reverse lookup of m.keys — so rebinds
// from the global config are reflected; the TUI config's own keys are left
// out here and listed once under grpTUI instead). At most two bound keys are
// shown, shortest first, to keep the column narrow.
func (m *Model) keyLabel(c command) string {
	var parts []string
	if c.action != "" {
		var bound []string
		for k, a := range m.keys {
			if a == c.action && !m.isTUIKey(k) {
				bound = append(bound, k)
			}
		}
		sort.Slice(bound, func(i, j int) bool {
			if len(bound[i]) != len(bound[j]) {
				return len(bound[i]) < len(bound[j])
			}
			return bound[i] < bound[j]
		})
		if len(bound) > 2 {
			bound = bound[:2]
		}
		parts = append(parts, prettyKeys(bound)...)
	}
	if c.keys != "" {
		parts = append(parts, c.keys)
	}
	return strings.Join(parts, " / ")
}

// prettyKeys turns bubbletea key names into what a user reads on a keyboard.
func prettyKeys(ks []string) []string {
	out := make([]string, len(ks))
	for i, k := range ks {
		switch k {
		case "tab":
			k = "Tab"
		case "shift+tab":
			k = "Shift+Tab"
		case "f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12":
			k = strings.ToUpper(k)
		}
		out[i] = k
	}
	return out
}

// fuzzyScore reports whether every rune of query appears in s in order
// (case-insensitive subsequence match) and, if so, how good the match is:
// higher is better. Consecutive runs, matches at word starts and a match at
// the very start all score extra, so "sp" ranks "split" above "swap-up".
func fuzzyScore(query, s string) (int, bool) {
	q := []rune(strings.ToLower(query))
	if len(q) == 0 {
		return 0, true
	}
	r := []rune(strings.ToLower(s))
	score, qi, prev := 0, 0, -2
	for i := 0; i < len(r) && qi < len(q); i++ {
		if r[i] != q[qi] {
			continue
		}
		score++
		if i == prev+1 {
			score += 3 // consecutive
		}
		if i == 0 {
			score += 4
		} else if !unicode.IsLetter(r[i-1]) && !unicode.IsDigit(r[i-1]) {
			score += 2 // word start
		}
		prev = i
		qi++
	}
	if qi < len(q) {
		return 0, false
	}
	return score - len(r)/8, true // mild preference for shorter targets
}
