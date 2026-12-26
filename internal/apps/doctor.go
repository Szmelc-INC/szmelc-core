package apps

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// What szmelc fix looks at in the files Core keeps: the commands of the apps
// it built, their builds, and what crashed runs left behind.

// Kinds of LinkIssue.
const (
	LinkMissing = "missing" // the command is not in the bin directory
	LinkStale   = "stale"   // Core's command there points to another file
	LinkForeign = "foreign" // another program took the name
	NotBuilt    = "unbuilt" // the build lacks the program: only a reinstall helps
)

// LinkIssue is a program of an app whose command is not as it should be.
type LinkIssue struct {
	Program string `json:"program"`
	Path    string `json:"path"`
	Kind    string `json:"kind"`
}

// CheckLinks compares the commands of an app Core built with its build. An
// app that is switched off has no commands, so only its build is checked.
func CheckLinks(name string, r Record) []LinkIssue {
	if _, err := os.Stat(appDir(name)); err != nil {
		return []LinkIssue{{Program: strings.Join(r.Bins, ", "), Path: appDir(name), Kind: NotBuilt}}
	}
	var out []LinkIssue
	for _, b := range r.Bins {
		built := false
		for _, n := range names(b) {
			target, p := filepath.Join(appDir(name), n), filepath.Join(BinDir(), n)
			if _, err := os.Stat(target); err != nil {
				continue
			}
			built = true
			if r.Off {
				continue
			}
			if _, err := os.Lstat(p); err != nil {
				out = append(out, LinkIssue{b, p, LinkMissing})
				continue
			}
			if !ours(p) {
				out = append(out, LinkIssue{b, p, LinkForeign})
				continue
			}
			if runtime.GOOS != "windows" {
				if t, _ := os.Readlink(p); t != target {
					out = append(out, LinkIssue{b, p, LinkStale})
				}
			} else if !sameSize(p, target) { // a copy: an older build's
				out = append(out, LinkIssue{b, p, LinkStale})
			}
		}
		if !built {
			out = append(out, LinkIssue{b, filepath.Join(appDir(name), exe(b)), NotBuilt})
		}
	}
	return out
}

func sameSize(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && x.Size() == y.Size()
}

// Relink puts the commands of an app back in place. Commands of other
// programs are left alone: link refuses to replace them.
func Relink(st *State, name string) error {
	r, ok := st.Apps[name]
	if !ok {
		return errors.New(name + " was not installed by szmelc")
	}
	if r.Off {
		return nil
	}
	return link(name, r.Bins)
}

// Dangling are commands Core put in the bin directory that lead nowhere: the
// build they point to is gone, or no installed app has such a program. Those
// of an app that is on are not listed: CheckLinks reports them, and a repair
// puts them back.
func Dangling(st *State) []string {
	es, err := os.ReadDir(BinDir())
	if err != nil {
		return nil
	}
	var known, on []string
	for _, r := range st.Apps {
		known = append(known, r.Bins...)
		if !r.Off {
			on = append(on, r.Bins...)
		}
	}
	var out []string
	for _, e := range es {
		n := e.Name()
		if strings.HasSuffix(n, ".szmelc-core") {
			continue
		}
		p := filepath.Join(BinDir(), n)
		if !ours(p) {
			continue
		}
		prog := n
		if runtime.GOOS == "windows" {
			prog = strings.TrimSuffix(n, filepath.Ext(n))
		}
		if slices.Contains(on, prog) {
			continue
		}
		_, err := os.Stat(p) // follows the link
		if err != nil || !slices.Contains(known, prog) {
			out = append(out, p)
		}
	}
	return out
}

// RemoveCommand deletes a command Core put in the bin directory, with its
// Windows marker.
func RemoveCommand(p string) error {
	if !ours(p) {
		return errors.New(p + " was not put there by szmelc")
	}
	_ = os.Remove(p + ".szmelc-core")
	return os.Remove(p)
}

// Leftovers are build directories of runs that crashed or were killed. A
// build in progress is younger than an hour.
func Leftovers() []string {
	ds, _ := filepath.Glob(filepath.Join(DataDir(), "apps", ".build-*"))
	var out []string
	for _, d := range ds {
		if st, err := os.Stat(d); err == nil && time.Since(st.ModTime()) > time.Hour {
			out = append(out, d)
		}
	}
	return out
}

// RemoveLeftover deletes a build directory Leftovers found.
func RemoveLeftover(d string) error {
	if filepath.Dir(d) != filepath.Join(DataDir(), "apps") || !strings.HasPrefix(filepath.Base(d), ".build-") {
		return errors.New(d + " is not a build directory of szmelc")
	}
	return os.RemoveAll(d)
}

// MissingFiles lists files of an Arch package that are gone from the disk.
// pacman also names files this user may not look at; those do not count.
func MissingFiles(pkg string) []string {
	out, _ := exec.Command("pacman", "-Qkq", pkg).Output() // exits 1 when files are missing
	var files []string
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if _, f, ok := strings.Cut(l, " "); ok && gone(f) {
			files = append(files, f)
		}
	}
	return files
}

func gone(f string) bool {
	_, err := os.Lstat(f)
	return errors.Is(err, fs.ErrNotExist)
}

// Built reports whether Core has a build of the app.
func Built(name string) bool {
	_, err := os.Stat(appDir(name))
	return err == nil
}
