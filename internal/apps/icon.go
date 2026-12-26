package apps

import (
	"bytes"
	"encoding/binary"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"sync"
	"unicode"
)

// Icons for launchers. An app with artwork of its own names it in the catalog
// (appicon.go). The rest get the Szmelc look: the rounded square of the szmelc.com favicon with the
// app's initials, and Core itself gets the favicon's "S". Drawn here, so no
// image tools are needed and the result is the same everywhere.

const iconSize = 256

// iconColors are background and letter colours (see ui-colors: accent, greys,
// silver, danger; never purple). The app name picks one, so it stays the same.
var iconColors = [][2]color.RGBA{
	{{0x10, 0x5c, 0x5c, 0xff}, {0xff, 0xff, 0xff, 0xff}},
	{{0x1b, 0x1b, 0x1b, 0xff}, {0x1f, 0x8a, 0x8a, 0xff}},
	{{0x13, 0x13, 0x13, 0xff}, {0xc0, 0xc0, 0xc0, 0xff}},
	{{0x75, 0x0f, 0x0f, 0xff}, {0xff, 0xff, 0xff, 0xff}},
}

// IconPNG draws the icon of a launcher: label is the text it shows (see
// iconLabel), seed picks the colours. An empty label is the Core logo.
func IconPNG(label, seed string) []byte {
	if label == "" {
		return coreIcon()
	}
	return drawIcon(label, seed)
}

// coreIcon is drawn once: every launch of szmelc launcher needs it twice.
var coreIcon = sync.OnceValue(func() []byte { return drawIcon("", "") })

func drawIcon(label, seed string) []byte {
	bg, fg := iconColors[0][0], iconColors[0][1]
	if label != "" {
		h := fnv.New32a()
		h.Write([]byte(seed))
		c := iconColors[h.Sum32()%uint32(len(iconColors))]
		bg, fg = c[0], c[1]
	}
	img := image.NewRGBA(image.Rect(0, 0, iconSize, iconSize))
	const ss = 4                // samples per pixel side
	const corner = iconSize / 8 // the radius: only corners and the logo need samples
	for y := range iconSize {
		for x := range iconSize {
			if label != "" && (x >= corner && x < iconSize-corner || y >= corner && y < iconSize-corner) {
				img.SetRGBA(x, y, bg)
				continue
			}
			var inBox, inMark int
			for sy := range ss {
				for sx := range ss {
					// In the favicon's 16-unit space.
					u := (float64(x) + (float64(sx)+0.5)/ss) * 16 / iconSize
					v := (float64(y) + (float64(sy)+0.5)/ss) * 16 / iconSize
					if inRoundRect(u, v, 16, 2) {
						inBox++
						if label == "" && inLogo(u, v) {
							inMark++
						}
					}
				}
			}
			if inBox == 0 {
				continue
			}
			c := mix(bg, fg, float64(inMark)/float64(inBox))
			c.A = uint8(255 * inBox / (ss * ss))
			img.SetRGBA(x, y, premultiply(c))
		}
	}
	if label != "" {
		drawLabel(img, label, fg)
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func inRoundRect(u, v, size, r float64) bool {
	cx := math.Max(r, math.Min(size-r, u))
	cy := math.Max(r, math.Min(size-r, v))
	return (u-cx)*(u-cx)+(v-cy)*(v-cy) <= r*r
}

// logo is the favicon's path, M11.5 4.5h-5a1.5 1.5 0 0 0 0 3h3a1.5 1.5 0 0 1
// 0 3h-5, as points: two straight lines and two half circles.
var logo = func() [][2]float64 {
	pts := [][2]float64{{11.5, 4.5}}
	arc := func(cx, cy, side float64) {
		for i := 0; i <= 16; i++ {
			t := math.Pi * float64(i) / 16
			pts = append(pts, [2]float64{cx + side*1.5*math.Sin(t), cy - 1.5*math.Cos(t)})
		}
	}
	arc(6.5, 6, -1) // from (6.5,4.5) round the left to (6.5,7.5)
	arc(9.5, 9, 1)  // from (9.5,7.5) round the right to (9.5,10.5)
	return append(pts, [2]float64{4.5, 10.5})
}()

// inLogo: within the 1.8-unit stroke of the path, with flat (butt) ends.
func inLogo(u, v float64) bool {
	const half = 0.9
	for i := 0; i+1 < len(logo); i++ {
		a, b := logo[i], logo[i+1]
		dx, dy := b[0]-a[0], b[1]-a[1]
		t := ((u-a[0])*dx + (v-a[1])*dy) / (dx*dx + dy*dy)
		if i == 0 && t < 0 || i == len(logo)-2 && t > 1 {
			continue
		}
		t = math.Max(0, math.Min(1, t))
		px, py := a[0]+t*dx-u, a[1]+t*dy-v
		if px*px+py*py <= half*half {
			return true
		}
	}
	return false
}

func mix(a, b color.RGBA, f float64) color.RGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x)*(1-f) + float64(y)*f + 0.5) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 0xff}
}

func premultiply(c color.RGBA) color.RGBA {
	p := func(x uint8) uint8 { return uint8(uint16(x) * uint16(c.A) / 255) }
	return color.RGBA{p(c.R), p(c.G), p(c.B), c.A}
}

// drawLabel writes up to three characters in the middle, in a 5×7 pixel font.
func drawLabel(img *image.RGBA, label string, fg color.RGBA) {
	n := len(label)
	cols := 6*n - 1 // 5 per glyph and 1 between
	cell := min(20, 200/cols)
	x0, y0 := (iconSize-cols*cell)/2, (iconSize-7*cell)/2
	for i, r := range label {
		g := glyphs[r]
		for row, line := range g {
			for col, ch := range line {
				if ch != '#' {
					continue
				}
				for y := range cell {
					for x := range cell {
						img.SetRGBA(x0+(6*i+col)*cell+x, y0+row*cell+y, fg)
					}
				}
			}
		}
	}
}

// iconLabel is what an icon shows for a launcher name: a short word whole
// (CTP, OCR), otherwise the first letters of the first two words (BashArmor:
// BA, claude-budget: CB) or of the only one (Termo: T).
func iconLabel(name string) string {
	var words []string
	var w []rune
	flush := func() {
		if len(w) > 0 {
			words = append(words, string(w))
			w = nil
		}
	}
	rs := []rune(name)
	for i, r := range rs {
		if _, ok := glyphs[unicode.ToUpper(r)]; !ok {
			flush()
			continue
		}
		// A capital after a small letter starts a word: BashArmor, CommanDOS.
		if len(w) > 0 && unicode.IsUpper(r) && i > 0 && unicode.IsLower(rs[i-1]) {
			flush()
		}
		w = append(w, r)
	}
	flush()
	switch {
	case len(words) == 0:
		return "S"
	case len(words) == 1 && len(words[0]) <= 3:
		return strings.ToUpper(words[0])
	case len(words) == 1:
		return strings.ToUpper(words[0][:1])
	}
	return strings.ToUpper(words[0][:1] + words[1][:1])
}

// ICO wraps a PNG into a Windows icon file (PNG icons work since Vista).
func ICO(pngData []byte) []byte {
	var b bytes.Buffer
	le := func(v ...any) {
		for _, x := range v {
			_ = binary.Write(&b, binary.LittleEndian, x)
		}
	}
	le(uint16(0), uint16(1), uint16(1))                         // ICONDIR: reserved, type icon, one image
	le(uint8(0), uint8(0), uint8(0), uint8(0))                  // 256×256 (0 means 256), no palette
	le(uint16(1), uint16(32), uint32(len(pngData)), uint32(22)) // planes, bits, size, offset
	b.Write(pngData)
	return b.Bytes()
}

// ICNS wraps a 256×256 PNG into a macOS icon file.
func ICNS(pngData []byte) []byte {
	var b bytes.Buffer
	b.WriteString("icns")
	_ = binary.Write(&b, binary.BigEndian, uint32(8+8+len(pngData)))
	b.WriteString("ic08") // 256×256, PNG data
	_ = binary.Write(&b, binary.BigEndian, uint32(8+len(pngData)))
	b.Write(pngData)
	return b.Bytes()
}

var glyphs = map[rune][7]string{
	'A': {".###.", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'B': {"####.", "#...#", "#...#", "####.", "#...#", "#...#", "####."},
	'C': {".###.", "#...#", "#....", "#....", "#....", "#...#", ".###."},
	'D': {"####.", "#...#", "#...#", "#...#", "#...#", "#...#", "####."},
	'E': {"#####", "#....", "#....", "####.", "#....", "#....", "#####"},
	'F': {"#####", "#....", "#....", "####.", "#....", "#....", "#...."},
	'G': {".###.", "#...#", "#....", "#.###", "#...#", "#...#", ".####"},
	'H': {"#...#", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'I': {".###.", "..#..", "..#..", "..#..", "..#..", "..#..", ".###."},
	'J': {"..###", "...#.", "...#.", "...#.", "...#.", "#..#.", ".##.."},
	'K': {"#...#", "#..#.", "#.#..", "##...", "#.#..", "#..#.", "#...#"},
	'L': {"#....", "#....", "#....", "#....", "#....", "#....", "#####"},
	'M': {"#...#", "##.##", "#.#.#", "#.#.#", "#...#", "#...#", "#...#"},
	'N': {"#...#", "#...#", "##..#", "#.#.#", "#..##", "#...#", "#...#"},
	'O': {".###.", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'P': {"####.", "#...#", "#...#", "####.", "#....", "#....", "#...."},
	'Q': {".###.", "#...#", "#...#", "#...#", "#.#.#", "#..#.", ".##.#"},
	'R': {"####.", "#...#", "#...#", "####.", "#.#..", "#..#.", "#...#"},
	'S': {".####", "#....", "#....", ".###.", "....#", "....#", "####."},
	'T': {"#####", "..#..", "..#..", "..#..", "..#..", "..#..", "..#.."},
	'U': {"#...#", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'V': {"#...#", "#...#", "#...#", "#...#", "#...#", ".#.#.", "..#.."},
	'W': {"#...#", "#...#", "#...#", "#.#.#", "#.#.#", "#.#.#", ".#.#."},
	'X': {"#...#", "#...#", ".#.#.", "..#..", ".#.#.", "#...#", "#...#"},
	'Y': {"#...#", "#...#", ".#.#.", "..#..", "..#..", "..#..", "..#.."},
	'Z': {"#####", "....#", "...#.", "..#..", ".#...", "#....", "#####"},
	'0': {".###.", "#...#", "#..##", "#.#.#", "##..#", "#...#", ".###."},
	'1': {"..#..", ".##..", "..#..", "..#..", "..#..", "..#..", ".###."},
	'2': {".###.", "#...#", "....#", "...#.", "..#..", ".#...", "#####"},
	'3': {"#####", "...#.", "..#..", "...#.", "....#", "#...#", ".###."},
	'4': {"...#.", "..##.", ".#.#.", "#..#.", "#####", "...#.", "...#."},
	'5': {"#####", "#....", "####.", "....#", "....#", "#...#", ".###."},
	'6': {"..##.", ".#...", "#....", "####.", "#...#", "#...#", ".###."},
	'7': {"#####", "....#", "...#.", "..#..", ".#...", ".#...", ".#..."},
	'8': {".###.", "#...#", "#...#", ".###.", "#...#", "#...#", ".###."},
	'9': {".###.", "#...#", "#...#", ".####", "....#", "...#.", ".##.."},
}
