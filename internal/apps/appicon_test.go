package apps

import (
	"bytes"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

func pngOf(size int) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, size, size)))
	return b.Bytes()
}

func TestAppIcon(t *testing.T) {
	good, up, hits := pngOf(iconSize), true, 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		switch r.URL.Path {
		case "/o/foo/HEAD/art/icon.png":
			hits++
			w.Write(good)
		case "/o/small/HEAD/icon.png":
			w.Write(pngOf(48))
		case "/o/html/HEAD/icon.png":
			w.Write([]byte("<html>"))
		case "/o/cut/HEAD/icon.png":
			w.Write(good[:len(good)-20])
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	defer func(u string) { catalog.RawURL = u }(catalog.RawURL)
	catalog.RawURL = s.URL
	home := t.TempDir()
	for _, v := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(v, home)
	}
	launcher := func(name, icon string) Launcher {
		a := catalog.App{Name: name, Repo: "o/" + name, Icon: icon}
		return Launcher{App: name, Program: name, Name: name, Icon: a.IconURL()}
	}
	foo := launcher("foo", "art/icon.png")
	foo2 := foo
	foo2.Program = "foo2"
	in := []Launcher{foo, foo2, launcher("small", "icon.png"), launcher("html", "icon.png"), launcher("cut", "icon.png"), launcher("gone", "icon.png"), launcher("none", "")}
	out := withIcons(in)
	for i, l := range out {
		if own := i < 2; own != (l.Icon != "") || own != bytes.Equal(iconOf(&l), good) {
			t.Errorf("%s: icon %q, own artwork expected: %v", l.Key(), l.Icon, own)
		}
	}
	if hits != 1 {
		t.Errorf("the icon of one app was downloaded %d times", hits)
	}
	if in[2].Icon == "" {
		t.Error("withIcons changed its argument")
	}
	up = false
	if l := withIcons([]Launcher{foo})[0]; l.Icon == "" || !bytes.Equal(iconOf(&l), good) {
		t.Error("offline: the last copy should do")
	}
}

func TestLeftovers(t *testing.T) {
	made := []Launcher{{App: "cdvd", Program: "cdvd", Files: []string{"/m/cDvD (Szmelc).lnk"}}}
	old := []Launcher{
		{App: "cdvd", Program: "cdvd", Files: []string{"/m/CDVD (Szmelc).lnk", "/wrap/cdvd"}},
		{App: "termo", Program: "termo", Files: []string{"/m/Termo.lnk"}},
	}
	// The new name differs only in case: on Windows that is the same file.
	if got := leftovers(old, made); len(got) != 1 || filepath.ToSlash(got[0]) != "/wrap/cdvd" {
		t.Errorf("leftovers %q", got)
	}
}
