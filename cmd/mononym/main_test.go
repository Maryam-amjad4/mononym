package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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
		{[]string{"people", "--csv", "--from", "de"}, 0, "Hauptstraße 14"},
		{[]string{"people", "--from", "XX"}, 2, "choose from: AU CA"},
		{[]string{"check", "localhost", "--cast", "missing.json"}, 2, "missing.json"},
		{[]string{"check", "localhost:1", "--dates", "whenever"}, 2, "way of writing a date"},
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
		{"allowed", []string{"check", s.Strict, "--only", "one-name", "--allow", "one-name"}, 0, "already known about"},
		{"allowed nobody", []string{"check", s.Strict, "--allow", "one-nam"}, 2, "nobody called"},
		{"british", []string{"check", s.Kind, "--from", "GB", "--only", "one-name,letters-postcode"}, 0, "All 2 people"},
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

// The files other people see: a report to send on, and the summary of a GitHub
// Actions run.
func TestReportsForOthers(t *testing.T) {
	if _, err := chrome.Find(); err != nil {
		t.Skip(err)
	}
	s, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	dir := t.TempDir()
	html, summary, cast := filepath.Join(dir, "r.html"), filepath.Join(dir, "s.md"), filepath.Join(dir, "cast.json")
	os.WriteFile(cast, []byte(`[{"id": "mine", "who": "Someone | else", "assumption": "a", "fix": "b", "fields": {"family": "Łoś"}}]`), 0o600)
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_STEP_SUMMARY", summary)
	var out, errw strings.Builder
	if code := run([]string{"check", s.Strict, "--cast", cast, "--only", "mine, apostrophe,accents", "--html", html}, &out, &errw); code != 1 {
		t.Fatalf("exited %d: %s", code, errw.String())
	}
	page, _ := os.ReadFile(html)
	if n := strings.Count(string(page), "data:image/jpeg;base64,"); n != 2 {
		t.Errorf("%d pictures in the report", n)
	}
	md, _ := os.ReadFile(summary)
	if !strings.Contains(string(md), `| Someone \| else |`) {
		t.Errorf("summary:\n%s", md)
	}
	if !strings.Contains(errw.String(), "::error title=mine::") || !strings.Contains(errw.String(), "wrong details") {
		t.Errorf("annotations:\n%s", errw.String())
	}
}
