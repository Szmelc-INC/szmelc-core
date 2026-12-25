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
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

// Ready-made programs. An app can publish them in its GitHub releases, made by
// the shared workflow in Szmelc-INC/.github: one file per program, system and
// architecture, named like Core's own (AssetName), plus a SHA256SUMS file.

// ReleaseHost is where releases are downloaded from (tests point it elsewhere).
var ReleaseHost = "https://github.com"

// AssetName is the release file of a program for a system and architecture.
func AssetName(program, goos, goarch string) string {
	if goos == "windows" {
		return program + "_windows_" + goarch + ".exe"
	}
	return program + "_" + goos + "_" + goarch + ".gz"
}

// Release is a published release that has every program of an app for this
// system.
type Release struct {
	Tag  string // as tagged, e.g. v1.2.0
	base string // URL of its download directory
	sums []byte
}

// LatestRelease returns the tag of the newest release of a repository, or
// nothing. It follows no redirect and uses no API, so there is no rate limit.
func LatestRelease(ctx context.Context, repo string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, ReleaseHost+"/"+repo+"/releases/latest", nil)
	if err != nil {
		return ""
	}
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Do(req)
	if err != nil {
		return ""
	}
	r.Body.Close()
	_, tag, ok := strings.Cut(r.Header.Get("Location"), "/tag/")
	if !ok {
		return ""
	}
	return tag
}

// PreferRelease says whether Core should download ready programs instead of
// building them: on Windows, or when the build tools are missing. Elsewhere a
// build from source stays the default, as it always was. Scripts (copy, tree)
// need no build.
func PreferRelease(a *catalog.App) bool {
	if !compiled(a) {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	for _, t := range BuildTools(a) {
		if _, err := exec.LookPath(t); err != nil {
			return true
		}
	}
	return false
}

// compiled says whether the app is built by a compiler, so that a release can
// stand in for the build.
func compiled(a *catalog.App) bool {
	return a.Build != nil && (a.Build.Type == "go" || a.Build.Type == "make" || a.Build.Type == "cc")
}

// NeedsRelease says whether the app can only come from a release here: C on
// Windows, which has no make or cc that Core could install.
func NeedsRelease(a *catalog.App) bool {
	return runtime.GOOS == "windows" && compiled(a) && a.Build.Type != "go"
}

var releases sync.Map // repo -> *Release (nil: none usable)

// FindRelease returns the newest release of the app when it has every program
// for this system, or nil.
func FindRelease(ctx context.Context, a *catalog.App) *Release {
	if v, ok := releases.Load(a.Repo); ok {
		return v.(*Release)
	}
	var rel *Release
	if tag := LatestRelease(ctx, a.Repo); tag != "" {
		base := ReleaseHost + "/" + a.Repo + "/releases/download/" + tag + "/"
		if sums, err := catalog.Get(ctx, base+"SHA256SUMS"); err == nil {
			rel = &Release{Tag: tag, base: base, sums: sums}
			for _, p := range a.Programs() {
				if sumFor(sums, AssetName(p, runtime.GOOS, runtime.GOARCH)) == "" {
					rel = nil
					break
				}
			}
		}
	}
	releases.Store(a.Repo, rel)
	return rel
}

func sumFor(sums []byte, asset string) string {
	for _, l := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(l); len(f) == 2 && strings.TrimPrefix(f[1], "*") == asset {
			return f[0]
		}
	}
	return ""
}

// fetchChecked downloads one asset, checks it against SHA256SUMS and unpacks
// it when it is gzipped.
func fetchChecked(ctx context.Context, base, asset string, sums []byte) ([]byte, error) {
	want := sumFor(sums, asset)
	if want == "" {
		return nil, fmt.Errorf("%s is not in SHA256SUMS", asset)
	}
	b, err := catalog.Get(ctx, base+asset)
	if err != nil {
		return nil, err
	}
	got := sha256.Sum256(b)
	if want != hex.EncodeToString(got[:]) {
		return nil, fmt.Errorf("%s: checksum does not match SHA256SUMS", asset)
	}
	if !strings.HasSuffix(asset, ".gz") {
		return b, nil
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}

// fetchRelease writes every program of the app from the release into dir.
func fetchRelease(ctx context.Context, rel *Release, a *catalog.App, dir string) error {
	for _, p := range a.Programs() {
		b, err := fetchChecked(ctx, rel.base, AssetName(p, runtime.GOOS, runtime.GOARCH), rel.sums)
		if err != nil {
			return err
		}
		if err := os.WriteFile(dir+string(os.PathSeparator)+exe(p), b, 0o755); err != nil {
			return err
		}
	}
	return nil
}
