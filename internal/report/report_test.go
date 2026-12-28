package report

import (
	"strings"
	"testing"

	"github.com/navingamage/mononym/internal/form"
	"github.com/navingamage/mononym/internal/people"
)

func TestText(t *testing.T) {
	cast := people.All()
	r := &form.Report{URL: "http://localhost", Results: []form.Result{
		{Person: cast[1], Verdict: form.Refused, Where: "the browser", Messages: []form.Message{{Field: "Last name", Text: "Fill this in"}}},
		{Person: cast[2], Verdict: form.Altered, Typed: "Nora O'Brien", Kept: `Nora O\'Brien`},
		{Person: cast[3], Verdict: form.Accepted},
		{Person: cast[4], Verdict: form.Skipped},
	}}
	var b strings.Builder
	Text(&b, r, false)
	for _, want := range []string{
		"Turned away", "Last name: Fill this in", "assumed: Everyone has a family name", `shown  Nora O\'Brien`,
		"curly-apostrophe", "never showed a name back", "Of 3 people, 1 were turned away and 1 were let in",
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("missing %q in\n%s", want, b.String())
		}
	}
}
