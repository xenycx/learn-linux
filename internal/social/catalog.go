package social

import (
	"encoding/json"
	"strings"
)

// The look catalog: terminal themes, cursors and frame styles. Banners and
// backdrops live in looks.go. Everything is drawn in CSS or by xterm, so a
// new look is one line here, its CSS (frames, banners, backdrops) and its
// names in strings.json.

// TermTheme is a full lab terminal palette.
type TermTheme struct {
	Name   string
	Price  int
	BG, FG string
	Cursor string
	ANSI   [16]string // black red green yellow blue magenta cyan white, then the bright ones
}

// theme reads "bg fg cursor" plus the 16 ANSI colours, all space separated.
func theme(name string, price int, colors string) TermTheme {
	f := strings.Fields(colors)
	t := TermTheme{Name: name, Price: price, BG: f[0], FG: f[1], Cursor: f[2]}
	copy(t.ANSI[:], f[3:])
	return t
}

// Theme prices.
const (
	PriceTerm      = 80
	PriceTermRare  = 120
	PriceTermEpic  = 150
	PriceTermPlain = 60
	PriceCursor    = 30
	PriceFrame     = 50 // a family colour ring
	PriceFrameFine = 90
	PriceFrameRare = 160
	PriceFrameGold = 250
	PriceFlair     = 60 // a name badge
	PriceFlairRare = 120
	PriceFlairEpic = 200
)

// TermThemes are the lab terminal themes for sale, in shop order. The free
// default ("workshop") is not in the list.
var TermThemes = []TermTheme{
	theme("phosphor", PriceTerm, "#060b07 #8af0ad #5ee08a  #10201a #ff7b7b #5ee08a #c6f36b #5ee08a #8af0ad #7de8b0 #b8f5cc #3d6b4c #ff9c9c #8af0ad #d9fa9a #8af0ad #b8f5cc #a6f5cf #d4ffe0"),
	theme("amber", PriceTerm, "#0d0905 #ffcd80 #ffb547  #1f160b #ff7b5c #e0b54a #ffb547 #ffb547 #ffcd80 #f0c070 #ffe0ad #6b5233 #ff9c80 #f2cc6b #ffcd80 #ffcd80 #ffe0ad #ffd99a #fff0d4"),
	theme("ice", PriceTerm, "#070b10 #cfe6ff #8cc3ff  #121a24 #ff8a9a #7ee0c3 #e6d48a #8cc3ff #b4a8ff #7fd6f0 #e3f0ff #4a5d73 #ffa8b5 #a8f0da #f0e3a8 #b5d9ff #cdc4ff #a8e6f7 #ffffff"),
	theme("midnight", PriceTerm, "#0b1020 #d6deff #8fa8ff  #151c33 #ff7a93 #7fe0a8 #ffd479 #7aa2ff #c792ff #6fd6e8 #d6deff #4b567a #ff9aad #a2edc2 #ffe1a0 #a3bdff #d9b3ff #9ae6f2 #ffffff"),
	theme("forest", PriceTerm, "#0c140e #dfe8d0 #a3d977  #18241b #e06c5a #8fc46a #d9b45a #6fa3c4 #c48ab0 #6ac4a8 #dfe8d0 #4d5e4f #f08c7c #afe08a #ecd08a #95c0de #dcaacb #8adec4 #f5faef"),
	theme("desert", PriceTerm, "#17110b #f0dfc4 #e8a85c  #241a10 #e06b4c #a8b868 #e8a85c #7f9fbf #c4869e #7fb8a8 #f0dfc4 #6b5a45 #f08a6c #c4d48a #f5c48a #a3bdd9 #dca6bc #a3d4c4 #fff5e6"),
	theme("ocean", PriceTerm, "#04141a #cdeef2 #3fd0d0  #0b242c #ff7a7a #5ad6a0 #f2d36b #3fa8e0 #b48aff #3fd0d0 #cdeef2 #3b5c66 #ff9a9a #7fe8bf #f7e39a #6fc2f0 #cbaeff #7fe6e6 #f2ffff"),
	theme("dusk", PriceTerm, "#140f1c #eedcf0 #ff9a6b  #211a2b #ff6b7a #9ad68a #ffb36b #8a9aff #d68aff #6bd6c4 #eedcf0 #5c4d6b #ff8f9a #b8e6ad #ffcc94 #adb8ff #e6adff #94e6d9 #fff5ff"),
	theme("coffee", PriceTerm, "#15100c #e8d8c4 #c8925a  #221a14 #d4664f #9aa860 #d6a35a #7d93b0 #b07d94 #7fa89a #e8d8c4 #5e5045 #e0846f #b4c27e #e6bd80 #9eb0c8 #c89eb0 #9ec2b4 #faf0e6"),
	theme("fjord", PriceTerm, "#1a1f29 #d8dee9 #88c0d0  #232a36 #d08080 #a3c48c #e6c98a #81a1c1 #b48ead #88c0d0 #d8dee9 #5a6478 #e09a9a #bcd9a6 #f0dba8 #9ab9d9 #c9a6c4 #a6d4e0 #eceff4"),
	theme("ink", PriceTerm, "#0d1117 #f3ead8 #f3c86b  #161b22 #f2777a #8fd18f #f3c86b #79a8f2 #d295e6 #6fd0cf #f3ead8 #4e5866 #ff9a9c #aee3ae #f7d999 #9ec0f7 #e3b5f0 #96e0df #ffffff"),
	theme("mint", PriceTerm, "#08130f #d8f5ea #5ff0b8  #10221b #ff7a8a #5ff0b8 #e6e07a #6fb8f0 #c49af0 #4fe0d6 #d8f5ea #3f5e52 #ff9aa6 #94f5cf #f0eca6 #9acdf5 #d9bbf5 #8ae9e2 #f5fffb"),
	theme("lavender", PriceTerm, "#110f1a #e6e0fa #b49cff  #1c1929 #ff7a9a #8adba6 #f0d08a #8aa6ff #b49cff #7fd6e0 #e6e0fa #545070 #ff9ab3 #ade8c2 #f5dfad #adc0ff #cdbaff #a3e3eb #fbf9ff"),
	theme("sepia", PriceTerm, "#1a140d #ead9b8 #d9a55c  #2a2015 #c96a4a #a3a35c #d9a55c #8a8f9e #b0807a #8fa38a #ead9b8 #6b5a42 #dc8a6b #c2c27e #ecc185 #adb0bc #c9a09a #b0c2ab #faf0dc"),
	theme("mono", PriceTermPlain, "#0c0c0c #d4d4d4 #ffffff  #1c1c1c #b0b0b0 #c4c4c4 #d8d8d8 #a0a0a0 #bcbcbc #cccccc #e0e0e0 #5c5c5c #d0d0d0 #e0e0e0 #f0f0f0 #c8c8c8 #dcdcdc #e8e8e8 #ffffff"),
	theme("contrast", PriceTermPlain, "#000000 #ffffff #ffff00  #000000 #ff5555 #55ff55 #ffff55 #5599ff #ff55ff #55ffff #ffffff #808080 #ff8080 #80ff80 #ffff80 #80b3ff #ff80ff #80ffff #ffffff"),
	theme("matrix", PriceTermRare, "#000000 #33ff66 #33ff66  #001a08 #66ff33 #00cc44 #99ff66 #00ff55 #33cc77 #00ffaa #66ff99 #0a4d1f #99ff66 #33ff77 #ccff99 #33ff88 #66dd99 #33ffbb #ccffdd"),
	theme("sakura", PriceTermRare, "#170d14 #f6dde8 #ff8fbf  #24141f #ff6f8f #9ad69a #f2c68a #9ab0f0 #ff8fbf #8ad6d0 #f6dde8 #634a59 #ff94ad #b8e8b8 #f7dcb0 #bccbf7 #ffb3d6 #b0e8e3 #fff5fa"),
	theme("ember", PriceTermRare, "#140806 #ffe0d0 #ff6a2b  #241210 #ff4a3d #c4c45a #ffa23d #d47a5a #ff6a8a #e09a6a #ffe0d0 #6b4038 #ff7a6b #dcdc7f #ffc27a #e89a80 #ff94ad #f0b88f #fff5ee"),
	theme("paper", PriceTermRare, "#f5efe0 #2e2a24 #b5652b  #2e2a24 #b8322f #3f7a2c #6e5200 #2b5aa8 #8a3f8f #1f7a80 #6b6457 #6b6457 #c0392f #3f7f29 #7a5c00 #3d6fc4 #a352a8 #2a929a #1a1714"),
	theme("snow", PriceTermRare, "#f7f9fc #1f2633 #3d6fc4  #1f2633 #c4304a #2e8a52 #7a5300 #2f62c4 #8a45b8 #12808f #5c6678 #5c6678 #c93a52 #2b8a50 #855c00 #4a7fe0 #a35ad6 #1a9aab #0d1220"),
	theme("bios", PriceTermRare, "#0000a8 #ffffff #ffff55  #000000 #ff5555 #55ff55 #ffff55 #55ffff #ff55ff #55ffff #c0c0c0 #8080c0 #ff8080 #80ff80 #ffff80 #aaffff #ff80ff #aaffff #ffffff"),
	theme("svaneti", PriceTermRare, "#121411 #e0e2d6 #b8c48a  #1e211c #d4776a #a3b86b #d4b86a #7f9cad #a88aa3 #86b0a0 #e0e2d6 #5a5e54 #e3968a #bdd08a #e6cd8f #a0b8c6 #c2a8bd #a6c8bb #f7f8f2"),
	theme("neon", PriceTermEpic, "#07070c #f0f0ff #ff2bd6  #14141f #ff3366 #39ff88 #ffe933 #33a1ff #ff2bd6 #29f6ff #f0f0ff #50506b #ff6690 #7affb0 #fff07a #7ac2ff #ff73e6 #7afaff #ffffff"),
	theme("vapor", PriceTermEpic, "#120b1f #f2e6ff #ff71ce  #1f1433 #ff6b9e #05ffa1 #fffb96 #01cdfe #b967ff #01fff4 #f2e6ff #5c4a7a #ff94bb #5cffc0 #fffcb8 #5cdcfe #d09cff #5cfff8 #ffffff"),
	theme("cyber", PriceTermEpic, "#0a0e14 #c5f4ff #f9f871  #121a24 #ff3f6e #00f5a0 #f9f871 #00b3ff #d16bff #00e5ff #c5f4ff #3d5266 #ff7394 #66ffc4 #fbfa9e #66d1ff #e3a3ff #66efff #ffffff"),
	theme("kakheti", PriceTermEpic, "#160a10 #f2dfe2 #e0a84a  #26121b #e04a5f #a8c46b #e0a84a #8a8ad6 #c45a8a #6bb8a8 #f2dfe2 #6b4552 #f07085 #c4dc8f #f0c47a #adadeb #dc80aa #8fd1c4 #fff5f6"),
	theme("batumi", PriceTermEpic, "#061520 #dff2f7 #ffd166  #0d2433 #ff6b6b #5ce0a8 #ffd166 #4aa8ff #c08aff #3fd6e0 #dff2f7 #3d5c70 #ff8f8f #8aebc4 #ffe099 #7ac2ff #d6b0ff #7ae6ed #ffffff"),
	theme("kazbegi", PriceTermEpic, "#0f141b #eef4fb #cfe3ff  #1a222d #e8838a #9bd1b0 #e5d3a1 #9cc2eb #bfa9e0 #a3d9e6 #eef4fb #5b6777 #f2a3a8 #b9e3c9 #efe2bd #bdd7f2 #d4c4ec #c2e7f0 #ffffff"),
	theme("mtatsminda", PriceTermEpic, "#0a0c18 #f0e6cc #ffcc4d  #15182b #ff6f61 #8fd18a #ffcc4d #6b8aff #e08aff #4dd2e0 #f0e6cc #4f5373 #ff9085 #b0e3ad #ffdd85 #9ab0ff #ebb0ff #85e3ed #fffaeb"),
	theme("copper", PriceTerm, "#120c09 #f0dccb #e0884a  #1f1611 #e0604a #a8b05a #e0a04a #6f8fb0 #c07a8f #6fb0a0 #f0dccb #6b5244 #f07f6a #c2ca7a #f0bc72 #92aecb #d69aac #92cabd #fff3ea"),
	theme("slate", PriceTerm, "#0f1318 #d5dbe3 #9fb3c8  #1a2028 #e07a7a #8fc49a #e0c48a #7fa3d6 #b095d0 #7fc4cc #d5dbe3 #55606e #f09a9a #acd8b5 #ecd6a8 #a0bde6 #c8b2e3 #a0d8de #f5f8fb"),
	theme("moss", PriceTerm, "#0e110a #dfe3c8 #b5c46a  #191e12 #d06a50 #9cb85a #d6c060 #7a9cb0 #b88aa0 #78b09a #dfe3c8 #50573f #e08a70 #b8d07a #e6d488 #9cbac8 #cfa8ba #98c8b4 #f6f8ea"),
	theme("rust", PriceTerm, "#150b07 #f2d9c8 #d9622b  #24140d #e04a3a #b0a85a #e0903a #8a8fb0 #c86a7a #8ab0a0 #f2d9c8 #6b4636 #f06a5a #ccc47a #f0ac62 #a8adca #dc8a98 #a8cabe #fff1e8"),
	theme("plum", PriceTerm, "#150c18 #ecdcef #d68aff  #22152a #ff7096 #8ad6a0 #f0c27a #8a9cff #d68aff #7ad0d6 #ecdcef #5e4a66 #ff94b0 #ade6bf #f5d6a3 #adbaff #e6adff #a3e2e6 #fff7ff"),
	theme("steel", PriceTerm, "#0c1014 #cfd8e0 #4fd6ff  #161c22 #ff6b7f #6be0a8 #e8d27a #4fa8ff #a88cff #4fd6ff #cfd8e0 #4d5966 #ff92a0 #95ebc2 #f0e0a3 #80c2ff #c4b0ff #85e4ff #f2f7fb"),
	theme("honey", PriceTerm, "#110c04 #f5e4c0 #ffc23d  #1f1709 #ff7a52 #b8cc5a #ffc23d #7aa8d6 #d68aa8 #7ac2a8 #f5e4c0 #6b5630 #ff9a78 #d0e07e #ffd574 #9ec2e6 #e6aac2 #9ed6c2 #fff8e6"),
	theme("graphite", PriceTermPlain, "#16171a #c8c9cc #e6e6e6  #222327 #c79a9a #a3b8a3 #c9c09a #9aa8c4 #b8a3c4 #9ac0c0 #c8c9cc #5a5c62 #d8b0b0 #bccdbc #dbd3b2 #b2bed6 #ccbad6 #b2d3d3 #f0f0f2"),
	theme("abyss", PriceTermRare, "#02070d #b8e8f0 #2bf0d8  #08131c #ff5c7a #2bf0a0 #e6f05c #2b9cf0 #9c6bff #2bf0d8 #b8e8f0 #2f4a5c #ff85a0 #6bf5c0 #eff58a #6bbcf5 #bb9cff #6bf5e4 #e6fbff"),
	theme("oxide", PriceTermRare, "#0b1210 #d6e8df #4fc2a0  #14201c #e07a5a #4fc2a0 #d6b06a #5a9cb8 #b0849c #5ac2c2 #d6e8df #45605a #f09a7a #7fd8bc #e6c890 #80b8d0 #c8a2b6 #85d6d6 #f0faf5"),
	theme("linen", PriceTermRare, "#f3eee6 #3a3530 #c2571f  #3a3530 #b33a2e #4a7a32 #8a5d00 #2f5f9e #8a3f7a #1f7a74 #6e665c #6e665c #c94a3c #4f8a35 #9a6a00 #3f72b8 #a0508e #22908a #1f1b17"),
	theme("borjomi", PriceTermRare, "#061412 #d4f2ec #7fe0d0  #0d221f #ff7f7f #6fe0a8 #e8dc8a #5fb8e0 #b89cf0 #7fe0d0 #d4f2ec #3f5f5a #ff9f9f #9ff0c8 #f0e8ad #8fd0f0 #d0bcf5 #a8f0e4 #f2fffc"),
	theme("tbilisi", PriceTermEpic, "#160e0c #f5e3d6 #ff8a4c  #24180f #ff5f52 #9bd68a #ffb547 #6fb0e6 #e0849e #4fd0c0 #f5e3d6 #66524a #ff8578 #b8e6ab #ffcd80 #9ccbf0 #eca8bc #85e0d4 #fff8f2"),
	theme("colchis", PriceTermEpic, "#07120c #f0e8c8 #f2c14e  #10201a #e0604a #6ad08a #f2c14e #5aa0d0 #c08ad0 #4fc8b0 #f0e8c8 #44604e #f08070 #92e0aa #f7d47e #85bce0 #d6aae0 #7ad8c4 #fffbe8"),
	theme("infrared", PriceTermEpic, "#0c0608 #ffe0e6 #ff3d6e  #1c0e12 #ff3d6e #ffb03d #ffe03d #b05aff #ff5ad6 #ff8a5a #ffe0e6 #5c3a42 #ff7096 #ffc670 #ffec80 #c88aff #ff8ae4 #ffad8a #fff4f6"),
}

// WorkshopTheme is the free default palette.
var WorkshopTheme = theme("workshop", 0, "#0a0a0d #ecebf2 #ffb547  #17171d #ff6b6b #5ee08a #ffb547 #5aa8ff #ff6fae #3dd6c6 #ecebf2 #7d7c8e #ff8f8f #8af0ad #ffcd80 #8cc3ff #ff9cc8 #7de8de #ffffff")

// TermThemeOf finds a theme by name; "" or unknown gives the default.
func TermThemeOf(name string) TermTheme {
	for _, t := range TermThemes {
		if t.Name == name {
			return t
		}
	}
	return WorkshopTheme
}

// Light says whether the theme has a light background.
func (t TermTheme) Light() bool {
	return t.Name == "paper" || t.Name == "snow" || t.Name == "linen"
}

// Dir is the colour ls gives folders (bold blue, drawn bright).
func (t TermTheme) Dir() string { return t.ANSI[12] }

// Vars are CSS custom properties for a small preview.
func (t TermTheme) Vars() string {
	v := "--bg:" + t.BG + ";--fg:" + t.FG + ";--cur:" + t.Cursor + ";--usr:" + t.ANSI[10] + ";--dir:" + t.Dir() + ";--exe:" + t.ANSI[10]
	for i := 0; i < 8; i++ {
		v += ";--a" + string(rune('0'+i)) + ":" + t.ANSI[i+8]
	}
	return v
}

// JSON is the palette for xterm in the browser.
func (t TermTheme) JSON() string {
	b, _ := json.Marshal(map[string]any{"bg": t.BG, "fg": t.FG, "cursor": t.Cursor, "ansi": t.ANSI})
	return string(b)
}

// Cursors are the lab cursor styles ("" is the free blinking block).
var Cursors = []string{"bar", "underline", "steady", "steady-bar", "steady-underline"}

// FrameStyle is a styled avatar ring: a gradient, a glow or a line style.
type FrameStyle struct {
	Name  string
	Price int
	Color string // the base colour, used for the ring and glows
}

// FrameStyles are the styled frames, after the family colour rings.
var FrameStyles = []FrameStyle{
	{"dashed", PriceFrameFine, "#ffb547"},
	{"dotted", PriceFrameFine, "#3dd6c6"},
	{"double", PriceFrameFine, "#a98bff"},
	{"bronze", PriceFrameFine, "#cd8a4f"},
	{"silver", PriceFrameFine, "#c9d1dc"},
	{"ocean", PriceFrameFine, "#3fa8e0"},
	{"sunset", PriceFrameFine, "#ff7a5c"},
	{"toxic", PriceFrameFine, "#a8f03d"},
	{"candy", PriceFrameFine, "#ff8fc8"},
	{"aurora", PriceFrameRare, "#4fd1c5"},
	{"fire", PriceFrameRare, "#ff6a2b"},
	{"neon", PriceFrameRare, "#ff2bd6"},
	{"glitch", PriceFrameRare, "#29f6ff"},
	{"georgia", PriceFrameRare, "#e8323c"},
	{"rainbow", PriceFrameRare, "#ffb547"},
	{"pulse", PriceFrameRare, "#5ee08a"},
	{"spin", PriceFrameGold, "#ff6fae"},
	{"gold", PriceFrameGold, "#f2c14e"},
	{"hazard", PriceFrameFine, "#ffb547"},
	{"copper", PriceFrameFine, "#c8743c"},
	{"jade", PriceFrameFine, "#3dbf8a"},
	{"ruby", PriceFrameFine, "#e0304a"},
	{"amethyst", PriceFrameFine, "#a06bff"},
	{"ice", PriceFrameFine, "#8cc3ff"},
	{"segments", PriceFrameRare, "#5ee08a"},
	{"radar", PriceFrameRare, "#5ee08a"},
	{"lava", PriceFrameRare, "#ff5a1f"},
	{"frost", PriceFrameRare, "#bfe6ff"},
	{"plasma", PriceFrameRare, "#c35bff"},
	{"diamond", PriceFrameGold, "#e6f4ff"},
	{"forge", PriceFrameGold, "#ffb547"},
}

func frameStyle(name string) (FrameStyle, bool) {
	for _, f := range FrameStyles {
		if f.Name == name {
			return f, true
		}
	}
	return FrameStyle{}, false
}

// FrameClass is the extra CSS class of a styled frame item id ("" for a
// plain colour ring or none).
func FrameClass(id string) string {
	n, ok := strings.CutPrefix(id, "frame-")
	if !ok {
		return ""
	}
	if _, ok := frameStyle(n); ok {
		return "fr-" + n
	}
	return ""
}

// Flair is a name badge: a small key cap worn next to the learner's name on
// the profile, boards, people lists and the feed. It is bought, never
// earned, so it stays apart from the earned badges.
type Flair struct {
	Name  string
	Price int
	Glyph string // short mono text on the key
	Color string
	Icon  string // an SVG path (16 by 16) drawn instead of the glyph, for shapes fonts lack
}

// Flairs are the name badges for sale, in shop order.
var Flairs = []Flair{
	{"bootok", PriceFlair, "[OK]", "#5ee08a", ""},
	{"sudo", PriceFlair, "sudo", "#ff6b6b", ""},
	{"tilde", PriceFlair, "~", "#ffb547", ""},
	{"wq", PriceFlair, ":wq", "#8cc3ff", ""},
	{"regex", PriceFlair, ".*", "#3dd6c6", ""},
	{"coffee", PriceFlair, "c[_]", "#c8925a", ""},
	{"heart", PriceFlair, "<3", "#ff6fae", ""},
	{"owl", PriceFlair, "(o,o)", "#a98bff", ""},
	{"uptime", PriceFlairRare, "99.9%", "#c6e86b", ""},
	{"ka", PriceFlairRare, "ქ", "#e8323c", ""},
	{"star", PriceFlairRare, "*", "#f2c14e", "M8 1.2l2.1 4.3 4.7.7-3.4 3.3.8 4.7L8 12l-4.2 2.2.8-4.7L1.2 6.2l4.7-.7z"},
	{"crown", PriceFlairEpic, "^", "#f2c14e", "M2 12.2L1 4l4 3.2L8 2l3 5.2L15 4l-1 8.2zM2 13.4h12V15H2z"},
	{"rgb", PriceFlairEpic, "RGB", "#ff6fae", ""},
}

// FlairOf finds a name badge by name.
func FlairOf(name string) (Flair, bool) {
	for _, f := range Flairs {
		if f.Name == name {
			return f, true
		}
	}
	return Flair{}, false
}
