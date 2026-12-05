package social

import (
	"fmt"
	"html"
	"html/template"
	"regexp"
	"strings"
	"sync"

	"github.com/xenycx/learn-linux/internal/crew"
)

var (
	capMu    sync.Mutex
	capCache = map[string]template.HTML{}
	svgOpen  = regexp.MustCompile(`^<svg[^>]*>`)
)

// Keycap draws a badge as a keyboard key: the family colour as the rim, a
// crew face or a short mono glyph on top, and 1 to 3 tier lines on the
// front edge. locked keys are dark outlines. Cached by its inputs.
func Keycap(b Badge, tier int, locked bool, size int, title string) template.HTML {
	key := fmt.Sprintf("%s|%d|%v|%d|%s|%s|%s", b.ID, tier, locked, size, b.Glyph, b.Face, title)
	capMu.Lock()
	if h, ok := capCache[key]; ok {
		capMu.Unlock()
		return h
	}
	capMu.Unlock()

	rim := b.Color()
	special := b.Family == "special"
	var s strings.Builder
	cls := "keycap"
	if locked {
		cls += " kc-locked"
	}
	fmt.Fprintf(&s, `<svg class="%s" viewBox="0 0 64 64" width="%d" height="%d" role="img" aria-label="%s" style="--rim:%s">`, cls, size, size, html.EscapeString(title), rim)
	fmt.Fprintf(&s, `<title>%s</title>`, html.EscapeString(title))
	if special && !locked {
		s.WriteString(`<defs><linearGradient id="kc-sp" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#ffb547"/><stop offset=".5" stop-color="#ff6fae"/><stop offset="1" stop-color="#a98bff"/></linearGradient></defs>`)
		rim = "url(#kc-sp)"
	}
	if locked {
		// Outline only.
		s.WriteString(`<rect x="4" y="6" width="56" height="54" rx="12" fill="#0a0a0d" stroke="#4a4a57" stroke-width="2"/>`)
		s.WriteString(`<rect x="9" y="8" width="46" height="42" rx="9" fill="#17171d" stroke="#4a4a57" stroke-width="1.5" stroke-dasharray="3 3"/>`)
	} else {
		// Skirt (the key's side), then the top.
		fmt.Fprintf(&s, `<rect x="4" y="6" width="56" height="54" rx="12" fill="%s"/>`, rim)
		s.WriteString(`<rect x="4" y="6" width="56" height="54" rx="12" fill="#000" opacity=".38"/>`)
		fmt.Fprintf(&s, `<rect x="8" y="7" width="48" height="43" rx="9" fill="#1e1e26" stroke="%s" stroke-width="2.5"/>`, rim)
	}
	// Face or glyph.
	if b.Face != "" {
		face := string(crew.Face(b.Face, 30))
		face = svgOpen.ReplaceAllString(face, `<svg x="17" y="13" width="30" height="30" viewBox="0 0 64 64">`)
		if locked {
			fmt.Fprintf(&s, `<g opacity=".45" style="filter:grayscale(1)">%s</g>`, face)
		} else {
			s.WriteString(face)
		}
	} else {
		g := html.EscapeString(b.Glyph)
		fs := 17
		switch n := len([]rune(b.Glyph)); {
		case n >= 3:
			fs = 13
		case n == 1:
			fs = 22
		}
		col := "#ecebf2"
		if locked {
			col = "#6c6b7c"
		}
		fmt.Fprintf(&s, `<text x="32" y="29" text-anchor="middle" dominant-baseline="central" font-family="JetBrains Mono, ui-monospace, monospace" font-weight="800" font-size="%d" fill="%s">%s</text>`, fs, col, g)
	}
	// Tier lines on the front edge: 1, 2 or 3.
	if b.Tiered() && tier > 0 && !locked {
		w := 8
		total := tier*w + (tier-1)*4
		x := 32 - total/2
		for i := 0; i < tier; i++ {
			fmt.Fprintf(&s, `<rect x="%d" y="53" width="%d" height="3" rx="1.5" fill="#ecebf2"/>`, x+i*(w+4), w)
		}
	}
	s.WriteString(`</svg>`)
	h := template.HTML(s.String())
	capMu.Lock()
	if len(capCache) > 4000 {
		capCache = map[string]template.HTML{}
	}
	capCache[key] = h
	capMu.Unlock()
	return h
}
