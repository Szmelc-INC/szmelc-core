package apps

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/Szmelc-INC/szmelc-core/internal/catalog"
)

// The app's own icon: a PNG in its repository, named by "icon" in the catalog.

const (
	maxIcon     = 1 << 20
	iconTimeout = 8 * time.Second // for all icons together: a launcher works without one
)

// withIcons downloads the icons of the launchers. One that cannot be had is
// left out of Icon, so the launcher gets a drawn icon and fix tries again.
func withIcons(ls []Launcher) []Launcher {
	ctx, cancel := context.WithTimeout(context.Background(), iconTimeout)
	defer cancel()
	ls = slices.Clone(ls)
	var wg sync.WaitGroup
	for i := range ls {
		l := &ls[i]
		// Programs of one app share an icon: the first downloads it.
		if l.Icon != "" && slices.IndexFunc(ls, func(o Launcher) bool { return o.Icon == l.Icon }) == i {
			wg.Go(func() { l.art, _ = appIcon(ctx, l.App, l.Icon) })
		}
	}
	wg.Wait()
	for i := range ls {
		l := &ls[i]
		if l.Icon != "" {
			l.art = ls[slices.IndexFunc(ls, func(o Launcher) bool { return o.Icon == l.Icon })].art
		}
	}
	for i := range ls {
		if ls[i].art == nil {
			ls[i].Icon = ""
		}
	}
	return ls
}

// appIcon downloads an icon; without a network the last copy does.
func appIcon(ctx context.Context, app, url string) ([]byte, error) {
	file := filepath.Join(catalog.CacheDir(), "icons", fileName(app)+".png")
	b, err := catalog.Get(ctx, url)
	if err == nil {
		err = checkIcon(b)
	}
	if err != nil {
		if old, e := os.ReadFile(file); e == nil && checkIcon(old) == nil {
			return old, nil
		}
		return nil, err
	}
	if os.MkdirAll(filepath.Dir(file), 0o755) == nil {
		_ = catalog.WriteFile(file, b, 0o644)
	}
	return b, nil
}

// checkIcon: the icon theme directory, ICO and ICNS all promise 256×256.
func checkIcon(b []byte) error {
	if len(b) > maxIcon {
		return fmt.Errorf("icon too large: %d bytes", len(b))
	}
	c, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return err
	}
	if c.Width != iconSize || c.Height != iconSize {
		return fmt.Errorf("icon is %d×%d, not %d×%d", c.Width, c.Height, iconSize, iconSize)
	}
	_, err = png.Decode(bytes.NewReader(b))
	return err
}
