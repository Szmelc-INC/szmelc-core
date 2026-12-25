package apps

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

// BuildTools lists programs needed to build an app.
func BuildTools(a *catalog.App) []string {
	switch a.Build.Type {
	case "go":
		return []string{"git", "go"}
	case "make":
		return []string{"git", "make", "cc"}
	case "cc":
		return []string{"git", "cc"}
	}
	return []string{"git"}
}

// Install builds the newest version of an app and links its programs into the
// user's bin directory. The old version stays in place until the new one is
// complete, so a failed build changes nothing.
func Install(ctx context.Context, st *State, a *catalog.App, log io.Writer) (Record, error) {
	old, had := st.Apps[a.Name]
	for _, b := range a.Programs() {
		if err := linkable(b); err != nil {
			return old, err
		}
	}
	if err := os.MkdirAll(filepath.Join(DataDir(), "apps"), 0o755); err != nil {
		return old, err
	}
	tmp, err := os.MkdirTemp(filepath.Join(DataDir(), "apps"), ".build-")
	if err != nil {
		return old, err
	}
	defer os.RemoveAll(tmp)
	src, out := filepath.Join(tmp, "src"), filepath.Join(tmp, "out")
	if err := os.Mkdir(out, 0o755); err != nil {
		return old, err
	}

	// Ready programs from a release, when Core would rather not build: no git,
	// no Go toolchain needed.
	if PreferRelease(a) {
		if rel := FindRelease(ctx, a); rel != nil {
			fmt.Fprintf(log, "downloading %s %s\n", a.Name, rel.Tag)
			if err := fetchRelease(ctx, rel, a, out); err != nil {
				return old, err
			}
			r := Record{Repo: a.Repo, Tag: rel.Tag, Version: strings.TrimPrefix(rel.Tag, "v"), Bins: a.Programs(), Off: old.Off}
			return finish(st, a, old, had, tmp, out, r)
		}
	}

	run := func(c *exec.Cmd) error {
		c.Stdout, c.Stderr = log, log
		if err := c.Run(); err != nil {
			return fmt.Errorf("%s: %w", strings.Join(c.Args[:min(2, len(c.Args))], " "), err)
		}
		return nil
	}
	if err := run(git(ctx, "", "clone", "--quiet", "--filter=blob:none", "--config", "core.autocrlf=false", a.URL()+".git", src)); err != nil {
		return old, err
	}
	rev, err := git(ctx, src, "rev-parse", "HEAD").Output()
	if err != nil {
		return old, err
	}
	count, _ := git(ctx, src, "rev-list", "--count", "HEAD").Output()
	r := Record{Repo: a.Repo, Commit: strings.TrimSpace(string(rev)), Bins: a.Programs(), Off: old.Off}
	r.Version = fmt.Sprintf("r%s.%s", strings.TrimSpace(string(count)), short(r.Commit))
	if a.Pkg != nil && strings.Contains(a.Pkg.Version, short(r.Commit)) {
		r.Version = a.Pkg.Version
	}

	if a.Build.Type == "make" {
		c := exec.CommandContext(ctx, "make")
		c.Dir = src
		if err := run(c); err != nil {
			return old, err
		}
	}
	for bin, from := range a.Build.Out {
		dst, from := filepath.Join(out, exe(bin)), filepath.FromSlash(from)
		var c *exec.Cmd
		switch a.Build.Type {
		case "go":
			c = exec.CommandContext(ctx, "go", "build", "-trimpath", "-ldflags", "-s -w", "-o", dst, "./"+from)
			c.Env = append(os.Environ(), "CGO_ENABLED=0")
		case "cc":
			c = exec.CommandContext(ctx, "cc", "-O2", "-o", dst, from)
		case "copy", "make", "tree":
			b, err := os.ReadFile(filepath.Join(src, from))
			if err != nil {
				return old, err
			}
			script := "" // copy and make: the program is copied out of the clone
			if a.Build.Type == "tree" {
				script = filepath.Join(appDir(a.Name), "tree", from)
			}
			files, err := programFiles(runtime.GOOS, bin, a.Build.Out[bin], b, appDir(a.Name), script, findBash)
			if err == nil {
				err = writeFiles(out, files)
			}
			if err != nil {
				return old, err
			}
			continue
		default:
			return old, fmt.Errorf("%s: unknown build type %q, try a newer szmelc", a.Name, a.Build.Type)
		}
		c.Dir = src
		if err := run(c); err != nil {
			return old, err
		}
	}

	if a.Build.Type == "tree" { // the whole clone stays: the programs need the files around them
		if err := os.Rename(src, filepath.Join(out, "tree")); err != nil {
			return old, err
		}
	}
	return finish(st, a, old, had, tmp, out, r)
}

// finish puts the programs in out in place of the app's old ones and links
// them. The old directory is restored when the swap fails.
func finish(st *State, a *catalog.App, old Record, had bool, tmp, out string, r Record) (Record, error) {
	// Swap directories; put the old one back when the second rename fails.
	dir, bak := appDir(a.Name), filepath.Join(tmp, "old")
	if err := os.Rename(dir, bak); err != nil && !errors.Is(err, os.ErrNotExist) {
		return old, err
	}
	if err := os.Rename(out, dir); err != nil {
		_ = os.Rename(bak, dir)
		return old, err
	}
	if had {
		unlink(old.Bins)
	}
	var err error
	if !r.Off {
		err = link(a.Name, r.Bins)
	}
	return r, errors.Join(err, st.set(a.Name, &r))
}

// Remove deletes an app that Core installed.
func Remove(st *State, name string) error {
	r, ok := st.Apps[name]
	if !ok {
		return fmt.Errorf("%s was not installed by szmelc", name)
	}
	unlink(r.Bins)
	if err := os.RemoveAll(appDir(name)); err != nil {
		return err
	}
	return st.set(name, nil)
}

// Switch turns an app on or off by adding or removing its commands; the build
// itself stays.
func Switch(st *State, name string, on bool) error {
	r, ok := st.Apps[name]
	if !ok {
		return fmt.Errorf("%s was not installed by szmelc", name)
	}
	if on {
		if err := link(name, r.Bins); err != nil {
			return err
		}
	} else {
		unlink(r.Bins)
	}
	r.Off = !on
	return st.set(name, &r)
}

// ours reports whether a command in the bin directory was put there by Core.
func ours(p string) bool {
	t, err := os.Readlink(p)
	if err == nil {
		return strings.HasPrefix(t, filepath.Join(DataDir(), "apps")+string(filepath.Separator))
	}
	if runtime.GOOS != "windows" {
		return false
	}
	_, err = os.Stat(p + ".szmelc-core")
	return err == nil
}

// linkable refuses to replace a command that belongs to something else.
func linkable(bin string) error {
	for _, n := range names(bin) {
		p := filepath.Join(BinDir(), n)
		if _, err := os.Lstat(p); err == nil && !ours(p) {
			return fmt.Errorf("%s already exists and was not installed by szmelc; move it away first", p)
		}
	}
	return nil
}

func link(name string, bins []string) error {
	for _, b := range bins {
		if err := linkable(b); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(BinDir(), 0o755); err != nil {
		return err
	}
	unlink(bins)
	for _, b := range bins {
		found := false
		for _, n := range names(b) {
			p, target := filepath.Join(BinDir(), n), filepath.Join(appDir(name), n)
			if _, err := os.Stat(target); err != nil {
				continue
			}
			found = true
			if runtime.GOOS != "windows" {
				if err := os.Symlink(target, p); err != nil {
					return err
				}
				continue
			}
			// Symbolic links need extra rights on Windows: copy and leave a marker.
			data, err := os.ReadFile(target)
			if err == nil {
				err = errors.Join(os.WriteFile(p, data, 0o755), os.WriteFile(p+".szmelc-core", nil, 0o644))
			}
			if err != nil {
				return err
			}
		}
		if !found {
			return fmt.Errorf("%s: program %s is missing from %s", name, b, appDir(name))
		}
	}
	return nil
}

func unlink(bins []string) {
	for _, b := range bins {
		for _, n := range names(b) {
			if p := filepath.Join(BinDir(), n); ours(p) {
				_ = os.Remove(p)
				_ = os.Remove(p + ".szmelc-core")
			}
		}
	}
}

// Units lists systemd units shipped by an Arch package, split into system and
// user ones. These are what on and off act on for packaged apps.
func Units(pkg string) (system, user []string) {
	out, err := exec.Command("pacman", "-Qlq", pkg).Output()
	if err != nil {
		return
	}
	for _, l := range strings.Split(string(out), "\n") {
		if !strings.HasSuffix(l, ".service") && !strings.HasSuffix(l, ".timer") && !strings.HasSuffix(l, ".socket") {
			continue
		}
		if strings.Contains(l, "/systemd/user/") {
			user = append(user, filepath.Base(l))
		} else if strings.Contains(l, "/systemd/system/") {
			system = append(system, filepath.Base(l))
		}
	}
	return
}
