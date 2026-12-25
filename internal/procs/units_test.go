package procs

import (
	"os"
	"testing"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParseSystemd(t *testing.T) {
	us := parseListUnits(fixture(t, "list-units.txt"), "user")
	if len(us) != 7 {
		t.Fatalf("%d units: %+v", len(us), us)
	}
	if b := us[2]; b.Name != "broken.service" || b.Active != "failed" || b.Description != "A Broken Thing" {
		t.Fatalf("bullet line: %+v", b)
	}
	files := parseUnitFiles(fixture(t, "list-unit-files.txt"))
	if files["gpm.path"] != "static" || files["wrapi.service"] != "enabled" || len(files) != 5 {
		t.Fatalf("files %v", files)
	}
	show := parseShow(fixture(t, "show.txt"))
	if len(show) != 4 || show[1]["Triggers"] != "claude-budget-watch.service" {
		t.Fatalf("show %v", show)
	}
	argv := ExecArgv(show[0]["ExecStart"])
	if len(argv) != 2 || argv[0] != "/home/u/.local/bin/wrapi" || argv[1] != "serve" {
		t.Fatalf("exec %q", argv)
	}
	if ts := Timestamp(show[1]["NextElapseUSecRealtime"]); ts.IsZero() || ts.Day() != 25 {
		t.Fatalf("next %v", ts)
	}
	if !Timestamp("n/a").IsZero() || !Timestamp("").IsZero() {
		t.Fatal("empty timestamps")
	}

	// Marking: by name, by the start command, and timers by what they trigger.
	byID := map[string]map[string]string{}
	for _, p := range show {
		byID[p["Id"]] = p
	}
	us = append(us, Unit{Name: "helper.service", Scope: "user", Load: "loaded"})
	for i := range us {
		p := byID[us[i].Name]
		us[i].Exec, us[i].Triggers = ExecArgv(p["ExecStart"]), p["Triggers"]
	}
	mark(us, testMatcher())
	got := map[string]string{}
	for _, u := range us {
		got[u.Name] = u.App
	}
	want := map[string]string{"wrapi.service": "wrapi", "claude-budget-watch.timer": "agentic-101", "szmelc-mem-ingest.service": "szmelc",
		"helper.service": "termo", "helper.timer": "termo", "accounts-daemon.service": "", "broken.service": ""}
	for n, w := range want {
		if got[n] != w {
			t.Errorf("%s: app %q, want %q", n, got[n], w)
		}
	}
}

func TestParseOtherInits(t *testing.T) {
	rc := parseOpenRC("Runlevel: default\n sshd                 [  started  ]\n cronie   [  stopped  ]\nDynamic Runlevel: hotplugged\n Runlevel: manual\n bad  [ crashed ]\n")
	if len(rc) != 3 || rc[0].Active != "active" || rc[0].Enabled != "default" || rc[1].Active != "inactive" || rc[2].Active != "failed" {
		t.Fatalf("openrc %+v", rc)
	}
	rv := parseRunit("run: /var/service/sshd: (pid 123) 4567s; run: log: (pid 120) 4567s\ndown: /var/service/ntpd: 10s, normally up\nfail: /var/service/x: unable to change to service directory: file does not exist\n")
	if len(rv) != 3 || rv[0].Name != "sshd" || rv[0].Active != "active" || rv[0].Sub != "(pid 123) 4567s" || rv[1].Active != "inactive" || rv[2].Active != "failed" {
		t.Fatalf("runit %+v", rv)
	}
	ld := parseLaunchctl("PID\tStatus\tLabel\n123\t0\tcom.szmelc.wrapi\n-\t78\tcom.apple.broken\n-\t0\tcom.apple.idle\n")
	if len(ld) != 3 || ld[0].Active != "active" || ld[1].Active != "failed" || ld[2].Active != "inactive" {
		t.Fatalf("launchd %+v", ld)
	}
	if Supported("s6") == nil || Supported("systemd") != nil && Supported("systemd").Error() != "not available on windows" {
		t.Fatal("Supported")
	}
	if a, err := Action("systemd", "restart", "user", "x.service"); err != nil || len(a) != 5 || a[1] != "--user" {
		t.Fatalf("action %q %v", a, err)
	}
	if _, err := Action("runit", "enable", "system", "x"); err == nil {
		t.Fatal("runit enable must fail")
	}
	if l, _ := LogsArgv("systemd", "user", "x.service", 50); l[len(l)-2] != "--user-unit" {
		t.Fatalf("logs %q", l)
	}
}
