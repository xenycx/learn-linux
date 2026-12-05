// Package og draws the 1200x630 share images (Open Graph) for profiles,
// certificates, badges and courses, straight into a PNG: dark ground, the
// amber accent, a terminal line, big text and the crew's family colours.
// Georgian text uses Noto Sans Georgian; fonts are embedded.
package og

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed fonts/NotoSans-Bold.ttf
var sansBold []byte

//go:embed fonts/NotoSans-Regular.ttf
var sansReg []byte

//go:embed fonts/NotoSansGeorgian-Bold.ttf
var geoBold []byte

//go:embed fonts/NotoSansGeorgian-Regular.ttf
var geoReg []byte

//go:embed fonts/NotoSansMono-Bold.ttf
var monoBold []byte

const W, H = 1200, 630

var (
	Ground = hex("#0e0e12")
	Raised = hex("#17171d")
	Rule   = hex("#34343f")
	Text   = hex("#ecebf2")
	Quiet  = hex("#a3a2b3")
	Faint  = hex("#7d7c8e")
	Amber  = hex("#ffb547")
	OK     = hex("#5ee08a")
)

func hex(s string) color.RGBA {
	s = strings.TrimPrefix(s, "#")
	var v [3]uint8
	for i := 0; i < 3 && len(s) >= i*2+2; i++ {
		var n uint8
		for _, c := range s[i*2 : i*2+2] {
			n <<= 4
			switch {
			case c >= '0' && c <= '9':
				n |= uint8(c - '0')
			case c >= 'a' && c <= 'f':
				n |= uint8(c - 'a' + 10)
			case c >= 'A' && c <= 'F':
				n |= uint8(c - 'A' + 10)
			}
		}
		v[i] = n
	}
	return color.RGBA{v[0], v[1], v[2], 255}
}

// Hex is a colour from #rrggbb.
func Hex(s string) color.RGBA { return hex(s) }

type fontSet struct {
	sans, sansR, geo, geoR, mono *opentype.Font
}

var (
	fontsOnce sync.Once
	fonts     fontSet
	faceMu    sync.Mutex
	faces     = map[string]font.Face{}
)

func loadFonts() {
	parse := func(b []byte) *opentype.Font {
		f, err := opentype.Parse(b)
		if err != nil {
			panic(err)
		}
		return f
	}
	fonts = fontSet{parse(sansBold), parse(sansReg), parse(geoBold), parse(geoReg), parse(monoBold)}
}

// Style picks a font family and weight.
type Style int

const (
	Bold Style = iota
	Regular
	Mono
)

func face(st Style, size float64, georgian bool) font.Face {
	fontsOnce.Do(loadFonts)
	key := string(rune('a'+int(st))) + string(rune('0'+boolInt(georgian))) + strings.Repeat("x", 0) + ftoa(size)
	faceMu.Lock()
	defer faceMu.Unlock()
	if f, ok := faces[key]; ok {
		return f
	}
	var src *opentype.Font
	switch {
	case st == Mono:
		src = fonts.mono
	case georgian && st == Bold:
		src = fonts.geo
	case georgian:
		src = fonts.geoR
	case st == Bold:
		src = fonts.sans
	default:
		src = fonts.sansR
	}
	f, err := opentype.NewFace(src, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic(err)
	}
	faces[key] = f
	return f
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func ftoa(f float64) string {
	n := int(f * 10)
	b := []byte{}
	if n == 0 {
		return "0"
	}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func isGeorgian(r rune) bool {
	return r >= 0x10A0 && r <= 0x10FF || r >= 0x1C90 && r <= 0x1CBF || r >= 0x2D00 && r <= 0x2D2F
}

// Canvas is one image being drawn.
type Canvas struct {
	img *image.RGBA
}

// New starts a canvas with the dark ground and a soft amber glow.
func New(accent color.RGBA) *Canvas {
	c := &Canvas{img: image.NewRGBA(image.Rect(0, 0, W, H))}
	draw.Draw(c.img, c.img.Bounds(), &image.Uniform{Ground}, image.Point{}, draw.Src)
	// Glow in the top right.
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			dx, dy := float64(x-W+200)/700, float64(y+120)/520
			d := dx*dx + dy*dy
			if d < 1 {
				a := (1 - d) * 0.16
				c.blend(x, y, accent, a)
			}
		}
	}
	return c
}

func (c *Canvas) blend(x, y int, col color.RGBA, a float64) {
	i := c.img.PixOffset(x, y)
	p := c.img.Pix
	p[i] = uint8(float64(p[i])*(1-a) + float64(col.R)*a)
	p[i+1] = uint8(float64(p[i+1])*(1-a) + float64(col.G)*a)
	p[i+2] = uint8(float64(p[i+2])*(1-a) + float64(col.B)*a)
	p[i+3] = 255
}

// RoundRect fills a rounded rectangle (anti-aliased corners).
func (c *Canvas) RoundRect(x0, y0, w, h, r int, col color.RGBA, alpha float64) {
	for y := y0; y < y0+h; y++ {
		if y < 0 || y >= H {
			continue
		}
		for x := x0; x < x0+w; x++ {
			if x < 0 || x >= W {
				continue
			}
			cov := 1.0
			cx, cy := -1.0, -1.0
			switch {
			case x < x0+r && y < y0+r:
				cx, cy = float64(x0+r), float64(y0+r)
			case x >= x0+w-r && y < y0+r:
				cx, cy = float64(x0+w-r), float64(y0+r)
			case x < x0+r && y >= y0+h-r:
				cx, cy = float64(x0+r), float64(y0+h-r)
			case x >= x0+w-r && y >= y0+h-r:
				cx, cy = float64(x0+w-r), float64(y0+h-r)
			}
			if cx >= 0 {
				dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
				d := dx*dx + dy*dy
				rr := float64(r)
				switch {
				case d > (rr+0.5)*(rr+0.5):
					cov = 0
				case d > (rr-0.5)*(rr-0.5):
					cov = (rr + 0.5) - sqrt(d)
				}
			}
			if cov > 0 {
				c.blend(x, y, col, cov*alpha)
			}
		}
	}
}

func sqrt(v float64) float64 {
	z := v / 2
	if z == 0 {
		return 0
	}
	for i := 0; i < 20; i++ {
		z -= (z*z - v) / (2 * z)
	}
	return z
}

// Measure is the width of s in px.
func Measure(s string, st Style, size float64) int {
	w := fixed.Int26_6(0)
	for _, r := range s {
		f := face(st, size, st != Mono && isGeorgian(r))
		a, ok := f.GlyphAdvance(r)
		if !ok {
			a, _ = face(st, size, !isGeorgian(r)).GlyphAdvance(r)
		}
		w += a
	}
	return w.Round()
}

// Text draws s with its baseline at y. It returns the width.
func (c *Canvas) Text(x, y int, s string, st Style, size float64, col color.RGBA) int {
	dot := fixed.P(x, y)
	src := &image.Uniform{col}
	for _, r := range s {
		f := face(st, size, st != Mono && isGeorgian(r))
		if _, ok := f.GlyphAdvance(r); !ok && st != Mono {
			f = face(st, size, !isGeorgian(r))
		}
		dr, mask, mp, adv, ok := f.Glyph(dot, r)
		if ok {
			draw.DrawMask(c.img, dr, src, image.Point{}, mask, mp, draw.Over)
		}
		dot.X += adv
	}
	return (dot.X - fixed.I(x)).Round()
}

// Fit shrinks the size until s fits in maxW (down to min), then cuts it.
func Fit(s string, st Style, size, minSize float64, maxW int) (string, float64) {
	for size > minSize && Measure(s, st, size) > maxW {
		size -= 2
	}
	r := []rune(s)
	for len(r) > 1 && Measure(string(r), st, size) > maxW {
		r = r[:len(r)-2]
		s = string(r) + "…"
	}
	return s, size
}

// Wrap breaks s into at most n lines of maxW.
func Wrap(s string, st Style, size float64, maxW, n int) []string {
	var lines []string
	cur := ""
	for _, w := range strings.Fields(s) {
		try := strings.TrimSpace(cur + " " + w)
		if Measure(try, st, size) > maxW && cur != "" {
			lines = append(lines, cur)
			cur = w
			if len(lines) == n {
				break
			}
			continue
		}
		cur = try
	}
	if cur != "" && len(lines) < n {
		lines = append(lines, cur)
	}
	if len(lines) == n && len(strings.Fields(strings.Join(lines, " "))) < len(strings.Fields(s)) {
		l, _ := Fit(lines[n-1]+" …", st, size, size, maxW)
		lines[n-1] = l
	}
	return lines
}

// Plate draws a crew name plate in its family colour; returns its width.
func (c *Canvas) Plate(x, y int, name string, col color.RGBA) int {
	w := Measure(name, Mono, 22) + 28
	c.RoundRect(x, y, w, 40, 8, col, 1)
	c.Text(x+14, y+28, name, Mono, 22, Ground)
	return w
}

// Keycap draws a badge key: rim colour, dark top, a glyph.
func (c *Canvas) Keycap(x, y, size int, rim color.RGBA, glyph string, tier int) {
	c.RoundRect(x, y+size/16, size, size-size/16, size/5, rim, 1)
	c.RoundRect(x, y+size/16, size, size-size/16, size/5, color.RGBA{0, 0, 0, 255}, 0.38)
	in := size / 14
	c.RoundRect(x+in, y, size-2*in, size*11/16, size/6, rim, 1)
	c.RoundRect(x+in+3, y+3, size-2*in-6, size*11/16-6, size/6-2, hex("#1e1e26"), 1)
	fs := float64(size) * 0.3
	if len([]rune(glyph)) >= 3 {
		fs = float64(size) * 0.22
	}
	gw := Measure(glyph, Mono, fs)
	c.Text(x+(size-gw)/2, y+size*11/32+int(fs*0.36), glyph, Mono, fs, Text)
	for i := 0; i < tier; i++ {
		lw := size / 8
		total := tier*lw + (tier-1)*size/16
		lx := x + (size-total)/2 + i*(lw+size/16)
		c.RoundRect(lx, y+size*13/16, lw, size/24+1, 2, Text, 1)
	}
}

// PNG encodes the image.
func (c *Canvas) PNG() []byte {
	var b bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	_ = enc.Encode(&b, c.img)
	return b.Bytes()
}

// Frame draws the shared parts: a top line with the site and a bottom rule.
func (c *Canvas) Frame(site, url string) {
	c.Text(72, 86, site, Bold, 28, Text)
	uw := Measure(url, Mono, 22)
	c.Text(W-72-uw, 86, url, Mono, 22, Faint)
	c.RoundRect(72, H-64, W-144, 2, 1, Rule, 1)
}
