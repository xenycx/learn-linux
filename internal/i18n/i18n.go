// Package i18n holds every UI string in Georgian (default) and English.
// strings.json was converted from the old src/lib/i18n.ts; values with
// arguments use fmt's %[1]v style. Add every new key to both languages.
package i18n

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"strings"
)

//go:embed strings.json
var raw []byte

var dict map[string]map[string]string

func init() {
	if err := json.Unmarshal(raw, &dict); err != nil {
		log.Fatalf("i18n: %v", err)
	}
	for k := range dict["ka"] {
		if _, ok := dict["en"][k]; !ok {
			log.Printf("i18n: %q has no English text", k)
		}
	}
}

// Langs are the site languages; the first is the default.
var Langs = []string{"ka", "en"}

func IsLang(s string) bool { return s == "ka" || s == "en" }

// T is the text for key in lang. %[n]v is replaced by the nth argument;
// extra arguments are ignored.
func T(lang, key string, args ...any) string {
	s, ok := dict[lang][key]
	if !ok {
		if s, ok = dict["en"][key]; !ok {
			return key
		}
	}
	if strings.Contains(s, "%[") {
		for i, a := range args {
			s = strings.ReplaceAll(s, fmt.Sprintf("%%[%d]v", i+1), fmt.Sprint(a))
		}
	}
	return strings.ReplaceAll(s, "%%", "%")
}

// Has says whether key exists.
func Has(key string) bool { _, ok := dict["en"][key]; return ok }
