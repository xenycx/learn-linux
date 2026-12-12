package web

import (
	"fmt"
	"html/template"
)

// Icons are Phosphor Icons (MIT), copied into icons_gen.go by tools/icons.mjs.
// Add one there and run the tool; never edit icons_gen.go by hand.
func icon(name string, size int) template.HTML {
	return template.HTML(fmt.Sprintf(`<svg class="icon" width="%d" height="%d" viewBox="0 0 256 256" fill="currentColor" aria-hidden="true"><path d="%s"/></svg>`, size, size, iconPaths[name]))
}
