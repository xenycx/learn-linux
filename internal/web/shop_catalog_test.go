package web

import (
	"os"
	"strings"
	"testing"

	"github.com/xenycx/learn-linux/internal/i18n"
	"github.com/xenycx/learn-linux/internal/social"
)

// Every look in the shop has a name in both languages.
func TestShopNames(t *testing.T) {
	for _, it := range social.ShopCatalog() {
		for _, l := range []string{"ka", "en"} {
			if v := i18n.T(l, "item."+it.ID); v == "item."+it.ID || v == "" {
				t.Errorf("%s: no name for %s", l, it.ID)
			}
		}
	}
	for _, b := range social.Banners {
		for _, l := range []string{"ka", "en"} {
			if i18n.T(l, "bn."+b.Name) == "bn."+b.Name {
				t.Errorf("%s: no banner name %s", l, b.Name)
			}
		}
	}
	for _, b := range social.Backdrops {
		for _, l := range []string{"ka", "en"} {
			if i18n.T(l, "bd."+b.Name) == "bd."+b.Name {
				t.Errorf("%s: no background name %s", l, b.Name)
			}
		}
	}
}

// Every styled frame, paid banner and name badge has its CSS.
func TestShopCSS(t *testing.T) {
	b, err := os.ReadFile("../../web/css/app.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	for _, f := range social.FrameStyles {
		if !strings.Contains(css, ".fr-"+f.Name+" ") {
			t.Errorf("no CSS for frame %s", f.Name)
		}
	}
	for _, l := range social.Banners {
		if !strings.Contains(css, ".bn-"+l.Name) {
			t.Errorf("no CSS for banner %s", l.Name)
		}
	}
	seen := map[string]bool{}
	for _, f := range social.Flairs {
		if seen[f.Name] || f.Glyph == "" || f.Price <= 0 {
			t.Errorf("bad name badge %+v", f)
		}
		seen[f.Name] = true
	}
}
