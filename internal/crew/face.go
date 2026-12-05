package crew

import (
	"fmt"
	"hash/fnv"
	"html/template"
	"strings"
)

const ink = "#0e0e12"

// Face is the member's face as inline SVG. The same name always gives the
// same face. size is the CSS size in px; the drawing is 64x64.
func Face(name string, size int) template.HTML {
	c := Get(name)
	h := fnv.New64a()
	h.Write([]byte(name))
	v := h.Sum64()
	pick := func(n int) int { r := int(v % uint64(n)); v /= uint64(n); return r }

	col := c.Color()
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="face" viewBox="0 0 64 64" width="%d" height="%d" aria-hidden="true" style="--rib:%s">`, size, size, col)

	// Topper behind the body.
	switch pick(5) {
	case 1: // antenna
		fmt.Fprintf(&b, `<path d="M32 14V5" stroke="%s" stroke-width="3" stroke-linecap="round"/><circle cx="32" cy="5" r="4" fill="%s" stroke="%s" stroke-width="2.5"/>`, ink, col, ink)
	case 2: // ears
		fmt.Fprintf(&b, `<circle cx="13" cy="17" r="7" fill="%s" stroke="%s" stroke-width="3"/><circle cx="51" cy="17" r="7" fill="%s" stroke="%s" stroke-width="3"/>`, col, ink, col, ink)
	case 3: // tuft
		fmt.Fprintf(&b, `<path d="M26 15l2-8M32 14V5M38 15l-2-8" stroke="%s" stroke-width="3" stroke-linecap="round"/>`, ink)
	case 4: // horns
		fmt.Fprintf(&b, `<path d="M18 18l-4-10 10 6M46 18l4-10-10 6" fill="%s" stroke="%s" stroke-width="2.5" stroke-linejoin="round"/>`, col, ink)
	}

	// Body.
	switch pick(4) {
	case 0:
		fmt.Fprintf(&b, `<rect x="9" y="12" width="46" height="46" rx="16" fill="%s" stroke="%s" stroke-width="3"/>`, col, ink)
	case 1: // tall capsule
		fmt.Fprintf(&b, `<rect x="13" y="10" width="38" height="50" rx="19" fill="%s" stroke="%s" stroke-width="3"/>`, col, ink)
	case 2: // terminal box with a title bar
		fmt.Fprintf(&b, `<rect x="8" y="13" width="48" height="44" rx="9" fill="%s" stroke="%s" stroke-width="3"/><path d="M8 22h48" stroke="%s" stroke-width="3"/><circle cx="15" cy="17.5" r="1.6" fill="%s"/><circle cx="20" cy="17.5" r="1.6" fill="%s"/>`, col, ink, ink, ink, ink)
	case 3: // round
		fmt.Fprintf(&b, `<circle cx="32" cy="36" r="23" fill="%s" stroke="%s" stroke-width="3"/>`, col, ink)
	}

	// Ribbon: a bow tie or a neck band.
	if pick(2) == 0 {
		fmt.Fprintf(&b, `<path d="M24 49l8 4-8 4zM40 49l-8 4 8 4z" fill="#ecebf2" stroke="%s" stroke-width="2" stroke-linejoin="round"/>`, ink)
	} else {
		fmt.Fprintf(&b, `<rect x="16" y="50" width="32" height="5" rx="2.5" fill="#ecebf2"/><circle cx="32" cy="52.5" r="3" fill="%s"/>`, ink)
	}

	// Eyes.
	ey := 31
	switch pick(5) {
	case 0:
		fmt.Fprintf(&b, `<circle cx="24" cy="%d" r="3.6" fill="%s"/><circle cx="40" cy="%d" r="3.6" fill="%s"/>`, ey, ink, ey, ink)
	case 1: // tall
		fmt.Fprintf(&b, `<rect x="21" y="%d" width="6" height="10" rx="3" fill="%s"/><rect x="37" y="%d" width="6" height="10" rx="3" fill="%s"/>`, ey-6, ink, ey-6, ink)
	case 2: // happy
		fmt.Fprintf(&b, `<path d="M20 %d q4-6 8 0M36 %d q4-6 8 0" fill="none" stroke="%s" stroke-width="3" stroke-linecap="round"/>`, ey+1, ey+1, ink)
	case 3: // one big eye
		fmt.Fprintf(&b, `<circle cx="32" cy="%d" r="8" fill="#ecebf2" stroke="%s" stroke-width="3"/><circle cx="33.5" cy="%d" r="3.4" fill="%s"/>`, ey-1, ink, ey, ink)
	case 4: // wink
		fmt.Fprintf(&b, `<circle cx="24" cy="%d" r="3.6" fill="%s"/><path d="M36 %d h8" stroke="%s" stroke-width="3" stroke-linecap="round"/>`, ey, ink, ey, ink)
	}

	// Mouth.
	my := 41
	switch pick(4) {
	case 0:
		fmt.Fprintf(&b, `<path d="M26 %d q6 5 12 0" fill="none" stroke="%s" stroke-width="3" stroke-linecap="round"/>`, my, ink)
	case 1:
		fmt.Fprintf(&b, `<path d="M27 %d h10" stroke="%s" stroke-width="3" stroke-linecap="round"/>`, my+1, ink)
	case 2:
		fmt.Fprintf(&b, `<ellipse cx="32" cy="%d" rx="3" ry="3.6" fill="%s"/>`, my+1, ink)
	case 3: // grin with a tooth
		fmt.Fprintf(&b, `<path d="M25 %d h14 q-1 7-7 7 q-6 0-7-7z" fill="%s"/><rect x="29" y="%d" width="4" height="3" fill="#ecebf2"/>`, my-1, ink, my-1)
	}
	b.WriteString(`</svg>`)
	return template.HTML(b.String())
}
