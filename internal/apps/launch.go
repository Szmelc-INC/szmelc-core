package apps

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Programs on disk. Elsewhere a program is one executable file. Windows starts
// only a few kinds of files by name, .exe and .cmd among them, so there a
// script gets a .cmd launcher that runs it with its interpreter. Launchers name
// the script by its final path: the directory a build happens in is renamed to
// the app's directory afterwards.

// names are the files a program can be in a bin directory, in the order
// Windows looks for them.
func names(prog string) []string {
	if runtime.GOOS == "windows" {
		return []string{prog + ".exe", prog + ".cmd"}
	}
	return []string{prog}
}

// writeFiles writes what programFiles returned into dir.
func writeFiles(dir string, files map[string][]byte) error {
	for n, b := range files {
		if err := os.WriteFile(filepath.Join(dir, n), b, 0o755); err != nil {
			return err
		}
	}
	return nil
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
		out[prog+".cmd"] = launcher(prog, cmdQuote(script))
	case ext == ".cmd" || ext == ".bat":
		if script == "" {
			out[prog+".cmd"] = data
			return out, nil
		}
		out[prog+".cmd"] = launcher(prog, "call "+cmdQuote(script))
	case ext == ".ps1":
		if script == "" {
			script = join(prog + ".ps1")
			out[prog+".ps1"] = data
		}
		out[prog+".cmd"] = launcher(prog, "powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "+cmdQuote(script))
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
		out[prog+".cmd"] = launcher(prog, cmdQuote(b)+" "+cmdQuote(strings.ReplaceAll(script, `\`, "/")))
	default:
		return nil, fmt.Errorf("%s (%s) is neither a Windows program nor a script Core can start", prog, src)
	}
	return out, nil
}

// launcher is a .cmd file that runs line with the caller's arguments and
// returns its exit code.
func launcher(prog, line string) []byte {
	return []byte("@echo off\r\nrem Szmelc Core launcher for " + prog + "\r\n" + line + " %*\r\nexit /b %errorlevel%\r\n")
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

// cmdQuote quotes a path for a .cmd file. Paths cannot hold a quote; a percent
// sign would start a variable.
func cmdQuote(s string) string { return `"` + strings.ReplaceAll(s, "%", "%%") + `"` }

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
	if b, err := exec.LookPath("bash"); err == nil {
		l := strings.ToLower(b)
		if !strings.Contains(l, `\system32\`) && !strings.Contains(l, `\windowsapps\`) {
			return b, nil
		}
	}
	return "", errors.New("needs bash from Git for Windows: winget install Git.Git")
}
