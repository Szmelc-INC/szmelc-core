package apps

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

// fakeReleases serves one release of repo with the given files; sums lists
// the checksum of each file unless it is overridden.
func fakeReleases(t *testing.T, repo, tag string, files map[string][]byte, sums map[string]string) {
	t.Helper()
	list := ""
	for name, b := range files {
		h := sha256.Sum256(b)
		sum := hex.EncodeToString(h[:])
		if s, ok := sums[name]; ok {
			sum = s
		}
		list += sum + "  " + name + "\n"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/"+repo+"/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/"+repo+"/releases/tag/"+tag, http.StatusFound)
	})
	mux.HandleFunc("/"+repo+"/releases/download/"+tag+"/", func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Base(r.URL.Path)
		if name == "SHA256SUMS" {
			io.WriteString(w, list)
			return
		}
		b, ok := files[name]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	old := ReleaseHost
	ReleaseHost = srv.URL
	t.Cleanup(func() { ReleaseHost = old })
	t.Setenv("PATH", t.TempDir()) // no git, no go: Core prefers the release
}

func gz(t *testing.T, s string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	io.WriteString(z, s)
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func asset(t *testing.T, prog, body string) (string, []byte) {
	name := AssetName(prog, runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		return name, []byte(body)
	}
	return name, gz(t, body)
}

func goApp(repo, prog string) *catalog.App {
	return &catalog.App{Name: prog, Repo: repo, Build: &catalog.Build{Type: "go", Out: map[string]string{prog: "."}}}
}

func TestInstallFromRelease(t *testing.T) {
	sandbox(t)
	name, b := asset(t, "relgood", "#!/bin/sh\necho hi\n")
	fakeReleases(t, "o/relgood", "v1.2.3", map[string][]byte{name: b}, nil)
	app := goApp("o/relgood", "relgood")
	if !PreferRelease(app) {
		t.Fatal("no build tools, yet a build is preferred")
	}
	st, _ := LoadState()
	r, err := Install(context.Background(), st, app, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if r.Tag != "v1.2.3" || r.Version != "1.2.3" || r.Commit != "" {
		t.Errorf("record %+v", r)
	}
	got, err := os.ReadFile(filepath.Join(BinDir(), exe("relgood")))
	if err != nil || string(got) != "#!/bin/sh\necho hi\n" {
		t.Errorf("installed program: %q %v", got, err)
	}
	if st2, _ := LoadState(); st2.Apps["relgood"].Tag != "v1.2.3" {
		t.Error("the release is not remembered")
	}
}

func TestReleaseWithBadChecksumIsRefused(t *testing.T) {
	sandbox(t)
	name, b := asset(t, "relbad", "evil")
	fakeReleases(t, "o/relbad", "v1.0.0", map[string][]byte{name: b}, map[string]string{name: fmt.Sprintf("%064d", 0)})
	st, _ := LoadState()
	if _, err := Install(context.Background(), st, goApp("o/relbad", "relbad"), io.Discard); err == nil {
		t.Fatal("installed a file whose checksum does not match")
	}
	if _, err := os.Stat(filepath.Join(BinDir(), exe("relbad"))); err == nil {
		t.Error("the program was linked anyway")
	}
}

func TestReleaseWithoutThisSystemIsSkipped(t *testing.T) {
	sandbox(t)
	other := AssetName("relmiss", "plan9", "amd64")
	fakeReleases(t, "o/relmiss", "v1.0.0", map[string][]byte{other: []byte("x")}, nil)
	if rel := FindRelease(context.Background(), goApp("o/relmiss", "relmiss")); rel != nil {
		t.Fatalf("release %s offered without a file for %s/%s", rel.Tag, runtime.GOOS, runtime.GOARCH)
	}
}
