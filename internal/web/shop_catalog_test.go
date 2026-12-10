package web

import (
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
