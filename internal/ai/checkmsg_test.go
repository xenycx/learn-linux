package ai

import (
	"testing"

	"github.com/xenycx/learn-linux/internal/workbook"
)

func TestBilingual(t *testing.T) {
	cases := map[string]bool{
		"Not yet: the table is missing.":                                                        true,
		"ჯერ არა: ცხრილი არ არსებობს.":                                                          false,
		"Not yet: ცხრილი PRICES_E6 ვერ მოიძებნა.":                                               false,
		"ჯერ არა: ფაილი $d/off.txt არ არსებობს. / Not yet: the file $d/off.txt does not exist.": true,
		"Not yet: no file / ჯერ არა: ფაილი არ არის":                                             true,
		"სწორია. / Correct.":                                                                    true,
		"ჯერ არა: /home/user/day3/x.txt არ არის.":                                               false,
	}
	for msg, want := range cases {
		if got := bilingual(msg); got != want {
			t.Errorf("bilingual(%q) = %v, want %v", msg, got, want)
		}
	}
}

func TestCheckMessageFailures(t *testing.T) {
	wb := &workbook.Workbook{Sections: []workbook.Section{
		{Type: "exercise", ID: "a", Check: `[ -f x ] || { echo "ჯერ არა: x არ არის."; exit 1; }`},
		{Type: "exercise", ID: "b", Check: `[ -f x ] || { echo "ჯერ არა: x არ არის. / Not yet: x is missing."; exit 1; }`},
	}}
	f := CheckMessageFailures(wb)
	if len(f) != 1 || f[0].ID != "a" {
		t.Fatalf("got %+v", f)
	}
}
