package web

import "testing"

func TestPyFiles(t *testing.T) {
	for in, want := range map[string]string{
		"Write `~/py-day2/greet/greet.py`: ask for a name":          "~/py-day2/greet/greet.py",
		"შექმენი ფაილი `~/py-day1/hello/hello.py`, რომელიც ბეჭდავს": "~/py-day1/hello/hello.py",
		"Write `~/hi.py`: ask for a name and a city":                 "~/hi.py",
		"In /home/user/py-day3/x/a.py":                               "~/py-day3/x/a.py",
		"No file here, python is fun.":                               "",
	} {
		if got := taskPyFile(in); got != want {
			t.Errorf("taskPyFile(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"cd ~/py-day2/examples && cat vars.py && python3 vars.py":  "~/py-day2/examples/vars.py",
		"cd ~/py-day2/examples && echo Nino | python3 greet.py":    "~/py-day2/examples/greet.py",
		"python3 -c 'print(type(\"5\"))'":                          "",
		"python3 ~/py-day1/examples/hello.py":                      "~/py-day1/examples/hello.py",
		"cd /home/user/py-day4/examples && python3 -u loop.py":     "~/py-day4/examples/loop.py",
		"ls -l":                                                    "",
	} {
		if got := examplePyFile(in); got != want {
			t.Errorf("examplePyFile(%q) = %q, want %q", in, got, want)
		}
	}
}
