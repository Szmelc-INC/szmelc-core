package apps

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func kinds(is []LinkIssue) []string {
	var out []string
	for _, i := range is {
		out = append(out, i.Program+":"+i.Kind)
	}
	return out
}

func TestCheckLinksAndRelink(t *testing.T) {
	sandbox(t)
	st, _ := LoadState()
	put(t, filepath.Join(appDir("foo"), names("foo")[0]), "#!/bin/sh\n")
	put(t, filepath.Join(appDir("foo"), names("bar")[0]), "#!/bin/sh\n")
	r := Record{Bins: []string{"foo", "bar", "gone"}}
	if err := st.set("foo", &r); err != nil {
		t.Fatal(err)
	}
	got := kinds(CheckLinks("foo", r))
	want := []string{"foo:missing", "bar:missing", "gone:unbuilt"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("got %v, want %v", got, want)
	}
	if err := link("foo", []string{"foo", "bar"}); err != nil {
		t.Fatal(err)
	}
	r.Bins = []string{"foo", "bar"}
	if got := CheckLinks("foo", r); len(got) != 0 {
		t.Fatalf("all in place, got %v", kinds(got))
	}
	// Somebody else takes bar: reported, never replaced.
	p := filepath.Join(BinDir(), names("bar")[0])
	_ = RemoveCommand(p)
	put(t, p, "foreign")
	if got := kinds(CheckLinks("foo", r)); len(got) != 1 || got[0] != "bar:foreign" {
		t.Fatalf("got %v", got)
	}
	if RemoveCommand(p) == nil {
		t.Error("removed a foreign command")
	}
	// Off: no commands are expected.
	r.Off = true
	if got := CheckLinks("foo", r); len(got) != 0 {
		t.Fatalf("off app, got %v", kinds(got))
	}
	// No build at all.
	if got := kinds(CheckLinks("nope", Record{Bins: []string{"x"}})); len(got) != 1 || got[0] != "x:unbuilt" {
		t.Fatalf("got %v", got)
	}
}

func TestRelinkPutsBackMissing(t *testing.T) {
	sandbox(t)
	st, _ := LoadState()
	put(t, filepath.Join(appDir("foo"), names("foo")[0]), "#!/bin/sh\n")
	if err := st.set("foo", &Record{Bins: []string{"foo"}}); err != nil {
		t.Fatal(err)
	}
	if err := Relink(st, "foo"); err != nil {
		t.Fatal(err)
	}
	if got := CheckLinks("foo", st.Apps["foo"]); len(got) != 0 {
		t.Fatalf("after relink: %v", kinds(got))
	}
}

func TestDanglingAndLeftovers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links")
	}
	sandbox(t)
	st, _ := LoadState()
	put(t, filepath.Join(appDir("foo"), "foo"), "#!/bin/sh\n")
	put(t, filepath.Join(appDir("old"), "old"), "#!/bin/sh\n")
	if err := link("foo", []string{"foo"}); err != nil {
		t.Fatal(err)
	}
	if err := link("old", []string{"old"}); err != nil {
		t.Fatal(err)
	}
	_ = st.set("foo", &Record{Bins: []string{"foo"}})
	put(t, filepath.Join(BinDir(), "mine"), "not ours")
	if d := Dangling(st); len(d) != 1 || filepath.Base(d[0]) != "old" {
		t.Fatalf("dangling: %v", d)
	}
	_ = os.RemoveAll(appDir("foo")) // the build is gone: a reinstall puts the command back
	if d := Dangling(st); len(d) != 1 {
		t.Fatalf("dangling: %v", d)
	}
	_ = st.set("foo", &Record{Bins: []string{"foo"}, Off: true}) // off: it should have no command
	if d := Dangling(st); len(d) != 2 {
		t.Fatalf("dangling: %v", d)
	}

	fresh := filepath.Join(DataDir(), "apps", ".build-1")
	old := filepath.Join(DataDir(), "apps", ".build-2")
	for _, d := range []string{fresh, old} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-2 * time.Hour)
	_ = os.Chtimes(old, past, past)
	l := Leftovers()
	if len(l) != 1 || l[0] != old {
		t.Fatalf("leftovers: %v", l)
	}
	if err := RemoveLeftover(l[0]); err != nil {
		t.Fatal(err)
	}
	if RemoveLeftover(appDir("foo")) == nil {
		t.Error("removed an app directory as a leftover")
	}
}
