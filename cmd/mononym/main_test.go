package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/navingamage/mononym/internal/chrome"
	"github.com/navingamage/mononym/internal/demo"
	"github.com/navingamage/mononym/internal/people"
)

func TestPermitted(t *testing.T) {
	for _, c := range []struct {
		url, allow string
		ok         bool
	}{
		{"http://localhost:3000/join", "", true},
		{"http://app.localhost/", "", true},
		{"https://shop.test/", "", true},
		{"http://127.0.0.1:80/", "", true},
		{"http://192.168.1.4/", "", true},
		{"https://example.org/join", "", false},
		{"https://localhost.example.org/", "", false},
		{"https://staging.example.org/", "staging.example.org", true},
		{"https://example.org/", "staging.example.org", false},
		{"http://8.8.8.8/", "", false},
	} {
		if err := permitted(c.url, c.allow); (err == nil) != c.ok {
			t.Errorf("permitted(%s, %q) = %v", c.url, c.allow, err)
		}
	}
}

func TestCommands(t *testing.T) {
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 2, "mononym check"},
		{[]string{"help"}, 0, "Exit status"},
		{[]string{"check"}, 2, "address of one page"},
		{[]string{"check", "https://example.org"}, 2, "--submit-to example.org"},
		{[]string{"check", "localhost", "--field", "shoe=#x"}, 2, "not a kind of field"},
		{[]string{"people"}, 0, "Everyone has a family name"},
	} {
		var out, errw strings.Builder
		if code := run(c.args, &out, &errw); code != c.code || !strings.Contains(out.String()+errw.String(), c.want) {
			t.Errorf("%v exited %d and printed %s%s", c.args, code, out.String(), errw.String())
		}
	}
	var out strings.Builder
	run([]string{"people", "--json"}, &out, &out)
	var all []people.Person
	if err := json.Unmarshal([]byte(out.String()), &all); err != nil || strings.Contains(out.String(), "{n}") || strings.Contains(out.String(), "|") {
		t.Errorf("fixtures are not usable: %v", err)
	}
}

func TestCheckAndFields(t *testing.T) {
	if _, err := chrome.Find(); err != nil {
		t.Skip(err)
	}
	s, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, c := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"refused", []string{"check", s.Strict, "--only", "one-name"}, 1, "Turned away"},
		{"accepted", []string{"check", s.Kind, "--only", "one-name,arabic"}, 0, "All 2 people"},
		{"mapped", []string{"check", s.Kind, "--only", "one-name", "--field", "full=[name=name]", "--success", "You are registered"}, 0, "All 1 people"},
		{"bad mapping", []string{"check", s.Kind, "--field", "full=#nowhere"}, 2, "does not match"},
		{"unknown person", []string{"check", s.Kind, "--only", "nobody"}, 2, "nobody called"},
		{"fields", []string{"fields", s.Strict}, 0, "Date of birth"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var out, errw strings.Builder
			if code := run(c.args, &out, &errw); code != c.code || !strings.Contains(out.String()+errw.String(), c.want) {
				t.Errorf("exited %d and printed\n%s%s", code, out.String(), errw.String())
			}
		})
	}
}
