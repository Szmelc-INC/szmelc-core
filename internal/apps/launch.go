package apps

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Programs on disk. Elsewhere a program is one executable file. Windows starts
// only a few kinds of files by name, so there a script gets a launcher: a copy
// of szmelc.exe named prog.exe with a prog.shim next to it naming the program
// and its first arguments (see RunShim). A real .exe works the same from
// PowerShell, cmd.exe and other programs, unlike a .cmd (quoting, Ctrl+C
// "Terminate batch job?", exit codes). Launchers name
// the script by its final path: the directory a build happens in is renamed to
// the app's directory afterwards.

// names are the files a program can be in a bin directory, in the order
// Windows looks for them.
func names(prog string) []string {
	if runtime.GOOS == "windows" {
		return []string{prog + ".exe", prog + ".shim", prog + ".cmd"}
	}
	return []string{prog}
}

// writeFiles writes what programFiles returned into dir. A nil .exe is a shim:
// a copy of this program.
func writeFiles(dir string, files map[string][]byte) error {
	for n, b := range files {
		p := filepath.Join(dir, n)
		if b == nil && strings.HasSuffix(n, ".exe") {
			self, err := Self()
			if err == nil {
				err = copyFile(self, p)
			}
			if err != nil {
				return err
			}
			continue
		}
		if err := os.WriteFile(p, b, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// copyFile hard-links src to dst when it can (same volume), else copies it.
func copyFile(src, dst string) error {
	_ = os.Remove(dst)
	if os.Link(src, dst) == nil {
		return nil
	}
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o755)
}

// shim is the .shim file of a launcher: the program, then one argument per
// line, put before the caller's arguments.
func shim(argv ...string) []byte { return []byte(strings.Join(argv, "\r\n") + "\r\n") }

// shimFile is the .shim next to program p, when p is a launcher.
func shimFile(p string) string {
	return strings.TrimSuffix(p, filepath.Ext(p)) + ".shim"
}

func isShim(p string) bool {
	_, err := os.Stat(shimFile(p))
	return err == nil
}

// RunShim runs the program a launcher names, when this executable is one
// (prog.exe with prog.shim next to it), and returns its exit code.
func RunShim() (int, bool) {
	if runtime.GOOS != "windows" {
		return 0, false
	}
	self, err := os.Executable()
	if err != nil {
		return 0, false
	}
	b, err := os.ReadFile(shimFile(self))
	if err != nil {
		return 0, false
	}
	var argv []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimRight(l, "\r"); l != "" {
			argv = append(argv, l)
		}
	}
	if len(argv) == 0 {
		fmt.Fprintln(os.Stderr, "szmelc: empty launcher", shimFile(self))
		return 1, true
	}
	// Ctrl+C reaches the whole console; the program decides, the shim waits.
	signal.Ignore(os.Interrupt)
	c := exec.Command(argv[0], append(argv[1:], os.Args[1:]...)...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode(), true
		}
		fmt.Fprintln(os.Stderr, "szmelc:", err)
		return 1, true
	}
	return 0, true
}

// programFiles returns the files of program prog, keyed by name. data is the
// program, read from src (a path inside the repository). With script set the
// program stays where it is, at script, and only a launcher is made; otherwise
// it is written next to the launcher, in final.
func programFiles(goos, prog, src string, data []byte, final, script string, bash func() (string, error)) (map[string][]byte, error) {
	out := map[string][]byte{}
	if goos != "windows" {
		if script == "" {
			out[prog] = data
			return out, nil
		}
		out[prog] = []byte("#!/bin/sh\n# Szmelc Core launcher for " + prog + "\nexec " + shQuote(script) + " \"$@\"\n")
		return out, nil
	}
	ext := strings.ToLower(path.Ext(src))
	join := func(n string) string { return final + `\` + n }
	switch {
	case bytes.HasPrefix(data, []byte("MZ")):
		if script == "" {
			out[prog+".exe"] = data
			return out, nil
		}
		out[prog+".exe"], out[prog+".shim"] = nil, shim(script)
	case ext == ".cmd" || ext == ".bat":
		if script == "" {
			out[prog+".cmd"] = data
			return out, nil
		}
		out[prog+".exe"], out[prog+".shim"] = nil, shim("cmd.exe", "/d", "/c", "call", script)
	case ext == ".ps1":
		if script == "" {
			script = join(prog + ".ps1")
			out[prog+".ps1"] = data
		}
		out[prog+".exe"], out[prog+".shim"] = nil, shim("powershell.exe", "-NoLogo", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", script)
	case bytes.HasPrefix(data, []byte("#!")):
		if in := interpreter(data); in != "sh" && in != "bash" && in != "dash" {
			return nil, fmt.Errorf("%s is a %s script, which Core cannot start on Windows", prog, in)
		}
		b, err := bash()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", prog, err)
		}
		if script == "" {
			script = join(prog)
			out[prog] = data
		}
		// bash gets C:/x/y: with backslashes the script's own dirname "$0" breaks.
		out[prog+".exe"], out[prog+".shim"] = nil, shim(b, strings.ReplaceAll(script, `\`, "/"))
	default:
		return nil, fmt.Errorf("%s (%s) is neither a Windows program nor a script Core can start", prog, src)
	}
	return out, nil
}

// interpreter is the program a script names in its first line, through env too.
func interpreter(data []byte) string {
	line, _, _ := bytes.Cut(data[2:], []byte("\n"))
	f := strings.Fields(strings.TrimSpace(string(line)))
	if len(f) == 0 {
		return ""
	}
	in := path.Base(f[0])
	if in == "env" {
		for _, a := range f[1:] {
			if !strings.HasPrefix(a, "-") {
				return path.Base(a)
			}
		}
	}
	return in
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// findBash finds the bash of Git for Windows. The bash.exe in System32 or
// WindowsApps starts WSL, which cannot see Windows paths the same way.
func findBash() (string, error) {
	if g, err := exec.LookPath("git"); err == nil {
		root := filepath.Dir(filepath.Dir(g)) // Git\cmd\git.exe or Git\bin\git.exe
		for _, c := range []string{filepath.Join(root, "bin", "bash.exe"), filepath.Join(root, "usr", "bin", "bash.exe")} {
			if _, err := os.Stat(c); err == nil {
				return c, nil
			}
		}
	}
	// scoop's git: git.exe in PATH is a shim, the real tree is under apps.
	scoop := os.Getenv("SCOOP")
	if scoop == "" && os.Getenv("USERPROFILE") != "" {
		scoop = filepath.Join(os.Getenv("USERPROFILE"), "scoop")
	}
	for _, root := range []string{scoop, os.Getenv("SCOOP_GLOBAL"), os.Getenv("ProgramData") + `\scoop`} {
		if c := filepath.Join(root, "apps", "git", "current", "bin", "bash.exe"); filepath.IsAbs(c) {
			if _, err := os.Stat(c); err == nil {
				return c, nil
			}
		}
	}
	// Any other bash in PATH, also one after System32's.
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		b := filepath.Join(d, "bash.exe")
		l := strings.ToLower(b)
		if strings.Contains(l, `\system32\`) || strings.Contains(l, `\windowsapps\`) || !filepath.IsAbs(b) {
			continue
		}
		if _, err := os.Stat(b); err == nil {
			return b, nil
		}
	}
	return "", errors.New("needs bash from Git for Windows: winget install Git.Git")
}
