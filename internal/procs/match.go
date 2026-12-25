// Package procs lists services and processes and tells which of them are
// Szmelc software.
package procs

import (
	"path/filepath"
	"strings"
)

// Matcher tells which Szmelc app a program, path or command belongs to.
// Programs match by exact base name; unit names by whole words, so short
// names like "ocr" never match "procrastinate".
type Matcher struct {
	names map[string]string // program or app name -> app
	dirs  []string          // paths under these belong to Szmelc
}

// NewMatcher builds a matcher from program -> app pairs and directories whose
// contents count as Szmelc ("szmelc" itself always matches).
func NewMatcher(programs map[string]string, dirs ...string) *Matcher {
	m := &Matcher{names: map[string]string{"szmelc": "szmelc"}}
	for p, app := range programs {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			m.names[p] = app
		}
	}
	for _, d := range dirs {
		if d != "" {
			m.dirs = append(m.dirs, filepath.Clean(d)+string(filepath.Separator))
		}
	}
	return m
}

// Names lists every known program and app name.
func (m *Matcher) Names() []string {
	if m == nil {
		return nil
	}
	out := make([]string, 0, len(m.names))
	for n := range m.names {
		out = append(out, n)
	}
	return out
}

func base(s string) string {
	s = strings.ToLower(s)
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	return strings.TrimSuffix(s, ".exe")
}

// Program matches a program name or path: exact base name, a Linux comm
// cut to 15 characters, or a path under one of the Szmelc directories.
func (m *Matcher) Program(s string) string {
	if m == nil || s == "" {
		return ""
	}
	b := base(s)
	if app, ok := m.names[b]; ok {
		return app
	}
	if len(b) == 15 {
		for n, app := range m.names {
			if strings.HasPrefix(n, b) {
				return app
			}
		}
	}
	if strings.ContainsAny(s, `/\`) {
		for _, d := range m.dirs {
			if strings.HasPrefix(s, d) {
				return "szmelc"
			}
		}
	}
	return ""
}

// interpreters run the program named by their first argument.
var interpreters = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "fish": true, "env": true,
	"python": true, "python3": true, "node": true, "bun": true, "deno": true, "perl": true, "ruby": true, "uv": true}

// Argv matches a command line by its program, or by the script an
// interpreter runs.
func (m *Matcher) Argv(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	if app := m.Program(argv[0]); app != "" {
		return app
	}
	b := base(argv[0])
	if !interpreters[b] && !strings.HasPrefix(b, "python") {
		return ""
	}
	for _, a := range argv[1:] {
		if strings.HasPrefix(a, "-") || strings.Contains(a, "=") {
			continue
		}
		return m.Program(a)
	}
	return ""
}

// Unit matches a unit name by whole words: "claude-budget-watch.timer"
// matches the program "claude-budget", "szmelc-mem.service" matches
// "szmelc".
func (m *Matcher) Unit(name string) string {
	if m == nil {
		return ""
	}
	stem := strings.ToLower(name)
	if i := strings.LastIndex(stem, "."); i > 0 {
		stem = stem[:i]
	}
	if app, ok := m.names[stem]; ok {
		return app
	}
	best, app := 0, ""
	for n, a := range m.names {
		if len(n) > best && wordIn(stem, n) {
			best, app = len(n), a
		}
	}
	return app
}

// wordIn reports whether w occurs in s between separators or the ends.
func wordIn(s, w string) bool {
	sep := func(c byte) bool { return c == '-' || c == '_' || c == '.' || c == '@' }
	for i := 0; ; {
		j := strings.Index(s[i:], w)
		if j < 0 {
			return false
		}
		j += i
		end := j + len(w)
		if (j == 0 || sep(s[j-1])) && (end == len(s) || sep(s[end])) {
			return true
		}
		i = j + 1
	}
}
