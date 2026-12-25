package procs

import "testing"

func testMatcher() *Matcher {
	return NewMatcher(map[string]string{"wrapi": "wrapi", "ocr": "ocr", "claude-budget": "agentic-101", "agentic": "agentic-101",
		"termo": "termo", "wiki-random-article": "wikiscripts", "szmelc-router": "szmelc-router"}, "/home/u/.local/share/szmelc-core")
}

func TestMatcher(t *testing.T) {
	m := testMatcher()
	for in, want := range map[string]string{
		"wrapi": "wrapi", "/home/u/.local/bin/wrapi": "wrapi", "WRAPI.EXE": "wrapi", "ocr": "ocr", "procr": "", "ocrmypdf": "",
		"wiki-random-art": "wikiscripts", "szmelc": "szmelc", "/home/u/.local/share/szmelc-core/src/x/bin": "szmelc", "claude": "", "": "",
	} {
		if got := m.Program(in); got != want {
			t.Errorf("Program(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"claude-budget-watch.timer": "agentic-101", "szmelc-mem-ingest.service": "szmelc", "szmelc-router.service": "szmelc-router",
		"wrapi@1.service": "wrapi", "procrastinate.service": "", "ocr.socket": "ocr", "ocrd.service": "", "accounts-daemon.service": "",
	} {
		if got := m.Unit(in); got != want {
			t.Errorf("Unit(%q) = %q, want %q", in, got, want)
		}
	}
	for _, c := range []struct {
		argv []string
		want string
	}{
		{[]string{"/usr/bin/python3", "-u", "/opt/termo", "x"}, "termo"},
		{[]string{"bash", "-c", "ocr"}, "ocr"},
		{[]string{"bash", "/usr/bin/ocrmypdf"}, ""},
		{[]string{"/usr/bin/env", "FOO=1", "wrapi"}, "wrapi"},
		{[]string{"vim", "wrapi"}, ""},
		{nil, ""},
	} {
		if got := m.Argv(c.argv); got != c.want {
			t.Errorf("Argv(%q) = %q, want %q", c.argv, got, c.want)
		}
	}
	var none *Matcher
	if none.Program("szmelc") != "" || none.Unit("szmelc.service") != "" {
		t.Error("nil matcher matched")
	}
}
