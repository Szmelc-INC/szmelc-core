package procs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Szmelc-INC/szmelc-core/internal/platform"
)

// Unit is a service, timer, socket or path unit (or what another init calls
// a service).
type Unit struct {
	Name        string    `json:"name"`
	Scope       string    `json:"scope"` // system or user
	Load        string    `json:"load,omitempty"`
	Active      string    `json:"active"` // active, inactive, failed, activating, ...
	Sub         string    `json:"sub,omitempty"`
	Enabled     string    `json:"enabled,omitempty"`
	Description string    `json:"description,omitempty"`
	Next        time.Time `json:"next,omitzero"` // next run of a timer
	Exec        []string  `json:"exec,omitempty"`
	Path        string    `json:"path,omitempty"`
	Triggers    string    `json:"triggers,omitempty"`
	App         string    `json:"app,omitempty"` // the Szmelc app it belongs to
}

// Key tells units of both scopes apart.
func (u Unit) Key() string { return u.Scope + "/" + u.Name }

// Type is the unit suffix: service, timer, socket, path.
func (u Unit) Type() string {
	if i := strings.LastIndex(u.Name, "."); i >= 0 {
		return u.Name[i+1:]
	}
	return "service"
}

// Units is what List found.
type Units struct {
	Init  string `json:"init"`
	Units []Unit `json:"units"`
	Note  string `json:"note,omitempty"` // a scope that could not be read, or why nothing is there
}

// Services lists units of one init system. Unit files and start commands
// change rarely and are slow to ask for, so they are kept between calls.
type Services struct {
	Init string

	mu     sync.Mutex
	props  map[string]map[string]string // key -> show properties
	files  map[string]string            // key -> unit file state
	readAt time.Time
}

// Kinds are the unit types listed.
const kinds = "service,timer,socket,path"

// staticProps are read for every unit when unit files are read.
var staticProps = "Id,ExecStart,FragmentPath,Triggers,UnitFileState,NextElapseUSecRealtime"

// DetailProps are shown for one unit.
var DetailProps = []string{"Id", "Description", "LoadState", "ActiveState", "SubState", "UnitFileState", "MainPID", "MemoryCurrent",
	"CPUUsageNSec", "ActiveEnterTimestamp", "FragmentPath", "ExecStart", "NextElapseUSecRealtime", "LastTriggerUSec", "Triggers"}

// Supported says whether units can be listed here, and why not.
func Supported(init string) error {
	switch {
	case runtime.GOOS == "windows":
		return errors.New("not available on windows")
	case init == "systemd", init == "openrc", init == "runit", init == "launchd":
		return nil
	case init == "":
		return errors.New("no init system detected")
	}
	return fmt.Errorf("not supported on %s", init)
}

// List reads the units and marks Szmelc ones. full also reads unit files and
// start commands again; it happens anyway once a minute.
func (s *Services) List(m *Matcher, full bool) (Units, error) {
	res := Units{Init: s.Init}
	if err := Supported(s.Init); err != nil {
		return res, err
	}
	var err error
	switch s.Init {
	case "systemd":
		res.Units, res.Note, err = s.systemd(full)
	case "openrc":
		var out string
		out, err = output("rc-status", "-a", "-C")
		res.Units = parseOpenRC(out)
	case "runit":
		res.Units, err = runitUnits()
	case "launchd":
		var out string
		out, err = output("launchctl", "list")
		res.Units = parseLaunchctl(out)
	}
	mark(res.Units, m)
	sort.SliceStable(res.Units, func(i, j int) bool {
		a, b := res.Units[i], res.Units[j]
		if a.Scope != b.Scope {
			return a.Scope == "user"
		}
		return a.Name < b.Name
	})
	return res, err
}

func mark(us []Unit, m *Matcher) {
	apps := map[string]string{}
	for i := range us {
		u := &us[i]
		if u.App = m.Unit(u.Name); u.App == "" {
			if u.App = m.Argv(u.Exec); u.App == "" {
				u.App = m.Program(u.Path)
			}
		}
		if u.App != "" {
			apps[u.Scope+"/"+u.Name] = u.App
		}
	}
	for i := range us {
		if u := &us[i]; u.App == "" && u.Triggers != "" {
			for _, t := range strings.Fields(u.Triggers) {
				if a := apps[u.Scope+"/"+t]; a != "" {
					u.App = a
					break
				}
			}
		}
	}
}

func systemctl(scope string, args ...string) []string {
	argv := []string{"systemctl"}
	if scope == "user" {
		argv = append(argv, "--user")
	}
	return append(argv, args...)
}

func (s *Services) systemd(full bool) ([]Unit, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.props == nil || time.Since(s.readAt) > time.Minute {
		full = true
	}
	if full {
		s.props, s.files, s.readAt = map[string]map[string]string{}, map[string]string{}, time.Now()
	}
	type result struct {
		units []Unit
		err   error
	}
	scopes := []string{"system", "user"}
	res := make([]result, len(scopes))
	var wg sync.WaitGroup
	var mu sync.Mutex // guards props and files between the scopes
	for i, sc := range scopes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			us, err := s.scope(sc, full, &mu)
			res[i] = result{us, err}
		}()
	}
	wg.Wait()
	var all []Unit
	var notes []string
	for i, r := range res {
		if r.err != nil {
			notes = append(notes, scopes[i]+" units: "+firstLine(r.err.Error()))
		}
		all = append(all, r.units...)
	}
	if res[0].err != nil && res[1].err != nil {
		return nil, "", res[0].err
	}
	return all, strings.Join(notes, "; "), nil
}

func firstLine(s string) string { l, _, _ := strings.Cut(strings.TrimSpace(s), "\n"); return l }

func (s *Services) scope(sc string, full bool, mu *sync.Mutex) ([]Unit, error) {
	out, err := output(systemctl(sc, "list-units", "--all", "--type="+kinds, "--plain", "--no-legend", "--no-pager")...)
	if err != nil {
		return nil, err
	}
	units := parseListUnits(out, sc)
	seen := map[string]bool{}
	for _, u := range units {
		seen[u.Name] = true
	}
	if full {
		if out, err := output(systemctl(sc, "list-unit-files", "--type="+kinds, "--plain", "--no-legend", "--no-pager")...); err == nil {
			mu.Lock()
			for n, st := range parseUnitFiles(out) {
				s.files[sc+"/"+n] = st
			}
			mu.Unlock()
		}
	}
	// Unit files that are not loaded are listed too, without asking systemd
	// to load them: that is what makes `show` slow.
	var ask []string
	mu.Lock()
	for k, st := range s.files {
		if n, ok := strings.CutPrefix(k, sc+"/"); ok && !seen[n] && !strings.Contains(n, "@.") {
			units = append(units, Unit{Name: n, Scope: sc, Active: "inactive", Sub: "dead", Enabled: st})
		}
	}
	// Ask for the start commands of loaded units not seen yet, and for the
	// next run of timers, which changes every time one fires.
	for _, u := range units {
		if _, ok := s.props[u.Key()]; u.Load != "" && (!ok || u.Type() == "timer") {
			ask = append(ask, u.Name)
		}
	}
	mu.Unlock()
	if len(ask) > 0 {
		if out, err := output(systemctl(sc, append([]string{"show", "-p", staticProps, "--"}, ask...)...)...); err == nil || out != "" {
			mu.Lock()
			for _, p := range parseShow(out) {
				s.props[sc+"/"+p["Id"]] = p
			}
			mu.Unlock()
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for i := range units {
		u := &units[i]
		p := s.props[u.Key()]
		u.Exec, u.Path, u.Triggers = ExecArgv(p["ExecStart"]), p["FragmentPath"], p["Triggers"]
		u.Next = Timestamp(p["NextElapseUSecRealtime"])
		if st := p["UnitFileState"]; st != "" {
			u.Enabled = st
		} else if st := s.files[u.Key()]; st != "" && u.Enabled == "" {
			u.Enabled = st
		}
	}
	return units, nil
}

// Show reads the properties of one unit. An empty scope tries system, then user.
func (s *Services) Show(scope, name string) (map[string]string, string, error) {
	if s.Init != "systemd" {
		return nil, scope, fmt.Errorf("details need systemd, this system uses %s", orNone(s.Init))
	}
	scopes := []string{scope}
	if scope == "" {
		scopes = []string{"system", "user"}
	}
	var last error
	for _, sc := range scopes {
		out, err := output(systemctl(sc, "show", "-p", strings.Join(DetailProps, ","), "--", name)...)
		ps := parseShow(out)
		if err != nil {
			last = err
			continue
		}
		if len(ps) == 0 || ps[0]["LoadState"] == "not-found" {
			last = fmt.Errorf("%s: no such unit", name)
			continue
		}
		return ps[0], sc, nil
	}
	return nil, scope, last
}

func orNone(s string) string {
	if s == "" {
		return "no known init"
	}
	return s
}

// Verbs are the actions Action knows.
var Verbs = []string{"start", "stop", "restart", "enable", "disable"}

// Action is the command for start, stop, restart, enable or disable, without
// the root prefix system scope needs.
func Action(init, verb, scope, name string) ([]string, error) {
	switch init {
	case "systemd":
		return systemctl(scope, verb, "--", name), nil
	case "openrc":
		switch verb {
		case "enable":
			return []string{"rc-update", "add", name}, nil
		case "disable":
			return []string{"rc-update", "del", name}, nil
		}
		return []string{"rc-service", name, verb}, nil
	case "runit":
		v := map[string]string{"start": "up", "stop": "down", "restart": "restart"}[verb]
		if v == "" {
			return nil, fmt.Errorf("runit services are enabled by linking them into the service directory")
		}
		return []string{"sv", v, name}, nil
	}
	if err := Supported(init); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("%s on %s is not supported", verb, init)
}

// LogsArgv is the command that prints the last n log lines of a unit.
func LogsArgv(init, scope, name string, n int) ([]string, error) {
	if init != "systemd" {
		return nil, fmt.Errorf("logs need systemd's journal, this system uses %s", orNone(init))
	}
	argv := []string{"journalctl", "--no-pager", "-n", strconv.Itoa(n)}
	if scope == "user" {
		return append(argv, "--user-unit", name), nil
	}
	return append(argv, "-u", name), nil
}

// parseListUnits reads `systemctl list-units --plain --no-legend`:
// UNIT LOAD ACTIVE SUB DESCRIPTION. Units that are not found are skipped.
func parseListUnits(out, scope string) []Unit {
	var us []Unit
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) > 0 && (f[0] == "●" || f[0] == "*" || f[0] == "×") {
			f = f[1:]
		}
		if len(f) < 4 || f[1] == "not-found" {
			continue
		}
		u := Unit{Name: f[0], Scope: scope, Load: f[1], Active: f[2], Sub: f[3]}
		if len(f) > 4 {
			u.Description = strings.Join(f[4:], " ")
		}
		us = append(us, u)
	}
	return us
}

// parseUnitFiles reads `systemctl list-unit-files --plain --no-legend`:
// UNIT STATE [PRESET].
func parseUnitFiles(out string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if f := strings.Fields(l); len(f) >= 2 && strings.Contains(f[0], ".") {
			m[f[0]] = f[1]
		}
	}
	return m
}

// parseShow reads `systemctl show` of several units: blocks of KEY=VALUE
// separated by blank lines. The order of keys is systemd's, not the asked one.
func parseShow(out string) []map[string]string {
	var all []map[string]string
	cur := map[string]string{}
	flush := func() {
		if len(cur) > 0 {
			all = append(all, cur)
		}
		cur = map[string]string{}
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.TrimSpace(l) == "" {
			flush()
			continue
		}
		k, v, ok := strings.Cut(l, "=")
		if !ok {
			continue
		}
		if _, dup := cur[k]; !dup {
			cur[k] = v
		}
	}
	flush()
	return all
}

// ExecArgv takes the command out of an ExecStart property:
// "{ path=/bin/x ; argv[]=/bin/x serve ; ignore_errors=no ; ... }".
func ExecArgv(v string) []string {
	_, rest, ok := strings.Cut(v, "argv[]=")
	if !ok {
		return nil
	}
	if i := strings.Index(rest, " ;"); i >= 0 {
		rest = rest[:i]
	}
	return strings.Fields(rest)
}

// Timestamp parses a systemd time like "Fri 2026-12-25 17:30:00 CET"; empty,
// "n/a" and "0" are zero.
func Timestamp(v string) time.Time {
	v = strings.TrimSpace(v)
	if v == "" || v == "n/a" || v == "0" || v == "[not set]" {
		return time.Time{}
	}
	for _, layout := range []string{"Mon 2006-01-02 15:04:05 MST", "Mon 2006-01-02 15:04:05 -0700", "Mon 2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
			return t
		}
	}
	return time.Time{}
}

// parseOpenRC reads `rc-status -a -C`: "Runlevel: default" headers and
// " sshd   [  started  ]" lines.
func parseOpenRC(out string) []Unit {
	var us []Unit
	level := ""
	seen := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "Runlevel:"); ok {
			level = strings.TrimSpace(v)
			continue
		}
		open, end := strings.IndexByte(l, '['), strings.LastIndexByte(l, ']')
		f := strings.Fields(l)
		if open < 0 || end < open || len(f) == 0 || seen[f[0]] {
			continue
		}
		seen[f[0]] = true
		st := strings.Fields(l[open+1 : end])
		sub := strings.Join(st, " ")
		active := "inactive"
		switch {
		case len(st) > 0 && st[0] == "started":
			active = "active"
		case len(st) > 0 && (st[0] == "crashed" || st[0] == "failed"):
			active = "failed"
		case len(st) > 0 && (st[0] == "starting" || st[0] == "stopping"):
			active = st[0]
		}
		en := level
		if level == "hotplugged" || level == "needed/wanted" || level == "manual" || level == "" {
			en = "manual"
		}
		us = append(us, Unit{Name: f[0], Scope: "system", Active: active, Sub: sub, Enabled: en})
	}
	return us
}

func runitUnits() ([]Unit, error) {
	for _, d := range []string{"/var/service", "/etc/service", "/run/runit/service", "/etc/runit/runsvdir/default"} {
		ents, err := os.ReadDir(platform.Root + d)
		if err != nil || len(ents) == 0 {
			continue
		}
		argv := []string{"sv", "status"}
		for _, e := range ents {
			argv = append(argv, filepath.Join(d, e.Name()))
		}
		out, err := output(argv...)
		us := parseRunit(out)
		if len(us) == 0 && err != nil {
			return nil, err
		}
		return us, nil
	}
	return nil, errors.New("no runit service directory found")
}

// parseRunit reads `sv status DIR...`: "run: /var/service/sshd: (pid 12) 34s;
// run: log: ..." or "down: /var/service/x: 5s, normally up".
func parseRunit(out string) []Unit {
	var us []Unit
	for _, l := range strings.Split(out, "\n") {
		state, rest, ok := strings.Cut(strings.TrimSpace(l), ": ")
		if !ok {
			continue
		}
		path, info, _ := strings.Cut(rest, ": ")
		if path == "" {
			continue
		}
		info, _, _ = strings.Cut(info, ";")
		active := map[string]string{"run": "active", "down": "inactive", "finish": "deactivating"}[state]
		if strings.HasPrefix(state, "fail") || strings.HasPrefix(state, "warning") {
			active = "failed"
		}
		if active == "" {
			continue
		}
		us = append(us, Unit{Name: filepath.Base(path), Scope: "system", Active: active, Sub: strings.TrimSpace(info),
			Enabled: "enabled", Path: path})
	}
	return us
}

// parseLaunchctl reads `launchctl list`: PID STATUS LABEL, "-" for no pid.
func parseLaunchctl(out string) []Unit {
	var us []Unit
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) < 3 || f[0] == "PID" {
			continue
		}
		u := Unit{Name: f[2], Scope: "user", Active: "inactive", Sub: "exit " + f[1]}
		switch {
		case f[0] != "-":
			u.Active, u.Sub = "active", "pid "+f[0]
		case f[1] != "0":
			u.Active = "failed"
		}
		us = append(us, u)
	}
	return us
}
