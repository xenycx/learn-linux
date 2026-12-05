package i18n

import (
	"strings"
	"testing"
)

// Every key in both languages, and no long dashes anywhere (house style).
func TestStrings(t *testing.T) {
	for _, l := range Langs {
		other := "en"
		if l == "en" {
			other = "ka"
		}
		for k, v := range dict[l] {
			if _, ok := dict[other][k]; !ok {
				t.Errorf("%s: %q has no %s text", l, k, other)
			}
			if strings.ContainsAny(v, "—–") {
				t.Errorf("%s: %q has a long dash", l, k)
			}
		}
	}
}
