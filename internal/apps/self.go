package apps

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

// Module is Core's own module path, which identifies its binary.
const Module = "github.com/Szmelc-INC/szmelc-core"

// ReleaseURL is the GitHub releases page of Core.
var ReleaseURL = func() string {
	if u := os.Getenv("SZMELC_RELEASE_URL"); u != "" {
		return u
	}
	return "https://" + Module + "/releases"
}()

// Asset is the release file for this platform.
func Asset() string {
	if runtime.GOOS == "windows" {
		return "szmelc_windows_" + runtime.GOARCH + ".exe"
	}
	return "szmelc_" + runtime.GOOS + "_" + runtime.GOARCH + ".gz"
}

// IsCore reports whether a file is this program, in any version.
func IsCore(path string) bool {
	bi, err := buildinfo.ReadFile(path)
	return err == nil && bi.Main.Path == Module
}

// Self returns the path of the running program with links resolved.
func Self() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}

// Temporary reports whether the running copy is the one the bootstrap script
// downloaded, which nothing keeps once the temporary directory is cleaned.
func Temporary(path string) bool { return os.Getenv("SZMELC_SESSION") != "" && !InstalledSelf(path) }

// InstalledSelf reports whether path sits in one of the usual places.
func InstalledSelf(path string) bool {
	d := filepath.Dir(path)
	return d == BinDir() || d == SystemBin() || d == "/usr/bin"
}

// SystemBin is where a system-wide install goes.
func SystemBin() string {
	if p := os.Getenv("PREFIX"); strings.HasPrefix(p, "/data/data/com.termux") {
		return p + "/bin"
	}
	return "/usr/local/bin"
}

// OwnedByPacman reports whether a system package owns the file.
func OwnedByPacman(path string) bool {
	return exec.Command("pacman", "-Qoq", path).Run() == nil
}

// LatestSelf asks for the newest release version. It follows the redirect of
// the "latest" page instead of using the rate-limited API.
func LatestSelf(ctx context.Context) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, ReleaseURL+"/latest", nil)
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
	return strings.TrimPrefix(tag, "v")
}

// DownloadSelf fetches a release and checks it against its SHA256SUMS.
func DownloadSelf(ctx context.Context, version string) ([]byte, error) {
	base := ReleaseURL + "/download/v" + version + "/"
	sums, err := catalog.Get(ctx, base+"SHA256SUMS")
	if err != nil {
		return nil, err
	}
	b, err := catalog.Get(ctx, base+Asset())
	if err != nil {
		return nil, err
	}
	want := ""
	for _, l := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(l); len(f) == 2 && strings.TrimPrefix(f[1], "*") == Asset() {
			want = f[0]
		}
	}
	got := sha256.Sum256(b)
	if want != hex.EncodeToString(got[:]) {
		return nil, fmt.Errorf("%s: checksum does not match SHA256SUMS", Asset())
	}
	if !strings.HasSuffix(Asset(), ".gz") {
		return b, nil
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z)
}

// CheckTarget refuses to overwrite a different program.
func CheckTarget(target string) error {
	if _, err := os.Stat(target); errors.Is(err, os.ErrNotExist) {
		if _, err := os.Lstat(target); err != nil {
			return nil
		}
	}
	if IsCore(target) {
		return nil
	}
	return fmt.Errorf("%s is a different program, not Szmelc Core; it was left alone.\nChoose another name with --name, for example: szmelc install --user --name szc", target)
}

// PutSelf writes the program to target, replacing an older copy atomically.
func PutSelf(target string, b []byte) error {
	if err := CheckTarget(target); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if runtime.GOOS == "windows" { // a running .exe can be renamed, not replaced
		_ = os.Remove(target + ".old")
		_ = os.Rename(target, target+".old")
	}
	return catalog.WriteFile(target, b, 0o755)
}
