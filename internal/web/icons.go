package web

import (
	"fmt"
	"html/template"
)

// A small authored icon set: 24px grid, 2px round strokes, currentColor.
var iconPaths = map[string]string{
	"check":         "M5 12.5l4.5 4.5L19 7.5",
	"lock":          "M7 11V8a5 5 0 0 1 10 0v3M5.5 11h13v9.5h-13z",
	"arrow-right":   "M5 12h14M13 6l6 6-6 6",
	"arrow-left":    "M19 12H5M11 6l-6 6 6 6",
	"play":          "M8 5.5v13l10.5-6.5z",
	"terminal":      "M4 5h16v14H4zM7.5 9.5l3 2.5-3 2.5M12.5 15h4",
	"chevron-up":    "M6 15l6-6 6 6",
	"chevron-down":  "M6 9l6 6 6-6",
	"chevron-right": "M9 6l6 6-6 6",
	"book":          "M4 5.5C6.5 4.5 9.5 4.5 12 6c2.5-1.5 5.5-1.5 8-.5V19c-2.5-1-5.5-1-8 .5-2.5-1.5-5.5-1.5-8-.5zM12 6v13.5",
	"flask":         "M9.5 4h5M10.5 4v5.5L5.5 18a1.5 1.5 0 0 0 1.3 2.2h10.4a1.5 1.5 0 0 0 1.3-2.2l-5-8.5V4M8 14.5h8",
	"quiz":          "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM9.6 9.3a2.5 2.5 0 0 1 4.8.9c0 1.7-2.4 2.2-2.4 3.8M12 17h.01",
	"retry":         "M4.5 12a7.5 7.5 0 1 0 2.2-5.3M4.5 4.5v4h4",
	"x":             "M6.5 6.5l11 11M17.5 6.5l-11 11",
	"spark":         "M12 3.5l2.2 6.3 6.3 2.2-6.3 2.2L12 20.5l-2.2-6.3L3.5 12l6.3-2.2z",
	"bulb":          "M9 18h6M10 21h4M12 3a6 6 0 0 0-3.5 10.9c.6.5 1 1.2 1 2.1h5c0-.9.4-1.6 1-2.1A6 6 0 0 0 12 3z",
	"external":      "M14 4h6v6M20 4l-9 9M18 14v5.5H4.5V6H10",
	"user":          "M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4.5 20.5c1-4 4-6 7.5-6s6.5 2 7.5 6",
	"globe":         "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM3.5 12h17M12 3c2.5 2.5 3.5 5.5 3.5 9s-1 6.5-3.5 9c-2.5-2.5-3.5-5.5-3.5-9s1-6.5 3.5-9z",
	"route":         "M6 19a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM18 9a2 2 0 1 0 0-4 2 2 0 0 0 0 4zM6 15V9.5A2.5 2.5 0 0 1 8.5 7H16M18 9v5.5a2.5 2.5 0 0 1-2.5 2.5H8",
	"keyboard":      "M3.5 6.5h17v11h-17zM7 10h.01M10.5 10h.01M14 10h.01M17 10h.01M8 14h8",
	"clock":         "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2",
	"bell":          "M6 16.5V11a6 6 0 0 1 12 0v5.5l1.5 2H4.5zM10 20.5a2 2 0 0 0 4 0",
	"share":         "M12 15V4M8 8l4-4 4 4M5 12v7.5h14V12",
	"link":          "M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1",
	"download":      "M12 4v11M7.5 10.5L12 15l4.5-4.5M5 19.5h14",
	"gear":          "M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M5.3 5.3l2.1 2.1M16.6 16.6l2.1 2.1M5.3 18.7l2.1-2.1M16.6 7.4l2.1-2.1",
	"users":         "M9 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM2.5 20c.8-3.5 3.3-5.5 6.5-5.5s5.7 2 6.5 5.5M16 4.3a3.5 3.5 0 0 1 0 6.4M18 14.8c1.8.7 3 2.5 3.5 5.2",
	"eye":           "M2.5 12S6 5.5 12 5.5 21.5 12 21.5 12 18 18.5 12 18.5 2.5 12 2.5 12zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z",
	"flag":          "M5 21V4.5M5 4.5h11l-2 4 2 4H5",
	"search":        "M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zM15.5 15.5L20 20",
	"plus":          "M12 5v14M5 12h14",
	"trophy":        "M8 4.5h8v5a4 4 0 0 1-8 0zM8 6.5H4.5a3.5 3.5 0 0 0 3.8 4M16 6.5h3.5a3.5 3.5 0 0 1-3.8 4M12 13.5V17M8.5 20h7M10 17h4v3h-4z",
	"shield":        "M12 3l7.5 3v5.5c0 4.5-3.2 8-7.5 9.5-4.3-1.5-7.5-5-7.5-9.5V6z",
}

func icon(name string, size int) template.HTML {
	fill := "none"
	if name == "play" {
		fill = "currentColor"
	}
	return template.HTML(fmt.Sprintf(`<svg class="icon" width="%d" height="%d" viewBox="0 0 24 24" fill="%s" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="%s"/></svg>`, size, size, fill, iconPaths[name]))
}
