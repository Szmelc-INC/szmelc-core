// Package apps finds installed Szmelc software and installs, updates,
// switches and removes it.
package apps

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

// Record is an app that Core built and installed for this user.
type Record struct {
	Repo    string   `json:"repo"`
	Version string   `json:"version"`
	Commit  string   `json:"commit"`
	Tag     string   `json:"tag,omitempty"` // set when the programs came from this release instead of a build
	Bins    []string `json:"bins"`
	Off     bool     `json:"off,omitempty"`
}

// State is what Core remembers between runs.
type State struct {
	Apps map[string]Record `json:"apps"`
	path string
}

// DataDir holds built apps and the state file. The name is szmelc-core because
// ~/.local/share/szmelc may belong to another Szmelc program.
func DataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "szmelc-core")
	}
	if d := os.Getenv("LOCALAPPDATA"); runtime.GOOS == "windows" && d != "" {
		return filepath.Join(d, "szmelc-core")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "share", "szmelc-core")
}

// BinDir is the user's directory for commands.
func BinDir() string {
	if d := os.Getenv("XDG_BIN_HOME"); d != "" {
		return d
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(DataDir(), "bin")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "bin")
}

// LoadState reads the state file. A missing file is an empty state; a broken
// one is an error, because overwriting it would lose track of installed apps.
func LoadState() (*State, error) {
	s := &State{Apps: map[string]Record{}, path: filepath.Join(DataDir(), "state.json")}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("%s: %w", s.path, err)
	}
	if s.Apps == nil {
		s.Apps = map[string]Record{}
	}
	return s, nil
}

// set changes one record. The file is read again under a lock first, so several
// szmelc processes working at once do not lose each other's apps. A nil record
// removes the app.
func (s *State) set(name string, r *Record) error {
	unlock, err := lock(s.path)
	if err != nil {
		return err
	}
	defer unlock()
	now, err := LoadState()
	if err != nil {
		return err
	}
	if r == nil {
		delete(now.Apps, name)
	} else {
		now.Apps[name] = *r
	}
	s.Apps = now.Apps
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return catalog.WriteFile(s.path, append(b, '\n'), 0o644)
}

// lock takes a lock on a file shared by several szmelc processes: a directory
// next to it, which only one process can create.
func lock(path string) (unlock func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	l := path + ".lock"
	for start := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		err := os.Mkdir(l, 0o755)
		if err == nil {
			return func() { _ = os.Remove(l) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		// Held for milliseconds in normal use: anything older was left by a crash.
		if st, err := os.Stat(l); err == nil && time.Since(st.ModTime()) > 10*time.Second {
			_ = os.Remove(l)
		}
		if time.Since(start) > 15*time.Second {
			return nil, fmt.Errorf("%s is locked by another szmelc", path)
		}
	}
}

func appDir(name string) string { return filepath.Join(DataDir(), "apps", name) }

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
