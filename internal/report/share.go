package report

import (
	_ "embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"strings"

	"github.com/navingamage/mononym/internal/form"
)

//go:embed report.html
var page string

var tmpl = template.Must(template.New("report").Funcs(template.FuncMap{
	"picture": func(b []byte) template.URL {
		return template.URL("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b))
	},
}).Parse(page))

// problems lists everyone who was refused or misnamed, the worst first.
func problems(r *form.Report) []form.Result {
	var out []form.Result
	for _, v := range []form.Verdict{form.Refused, form.Altered} {
		for _, x := range r.Results {
			if x.Verdict == v && !x.Allowed {
				out = append(out, x)
			}
		}
	}
	return out
}

// said is what happened to someone, on one line.
func said(x form.Result) string {
	var parts []string
	for _, m := range x.Messages {
		if m.Field != "" {
			parts = append(parts, m.Field+": "+m.Text)
		} else {
			parts = append(parts, m.Text)
		}
	}
	if x.Typed != "" {
		parts = append(parts, fmt.Sprintf("typed %q, shown %q", x.Typed, x.Kept))
	}
	return strings.Join(parts, " ")
}

// HTML writes one file with everything in it, pictures included, that can be
// sent to somebody who will never run the tool.
func HTML(w io.Writer, r *form.Report) error {
	type person struct {
		form.Result
		Said string
	}
	var rows []person
	for _, x := range problems(r) {
		rows = append(rows, person{x, said(x)})
	}
	var in, known, skipped []string
	for _, x := range r.Results {
		switch {
		case x.Allowed:
			known = append(known, x.Person.Who)
		case x.Verdict == form.Accepted:
			in = append(in, x.Person.Who)
		case x.Verdict == form.Skipped:
			skipped = append(skipped, x.Person.Who)
		}
	}
	return tmpl.Execute(w, map[string]any{"Report": r, "Rows": rows, "Summary": Summary(r), "In": in, "Known": known, "Skipped": skipped})
}

// cell makes text safe inside a Markdown table.
func cell(s string) string {
	return strings.NewReplacer("|", "\\|", "<", "&lt;", "\n", " ").Replace(s)
}

// Markdown writes the report for the summary page of a GitHub Actions run.
func Markdown(w io.Writer, r *form.Report) {
	fmt.Fprintf(w, "### Who the form turns away: %s\n\n%s\n\n", cell(r.URL), Summary(r))
	if rows := problems(r); len(rows) > 0 {
		fmt.Fprintf(w, "| Who | What happened | Assumed | Fix |\n|---|---|---|---|\n")
		for _, x := range rows {
			what := "❌ " + said(x)
			if x.Verdict == form.Altered {
				what = "⚠️ " + said(x)
			}
			fmt.Fprintf(w, "| %s | %s | %s | %s |\n", cell(x.Person.Who), cell(what), cell(x.Person.Assumption), cell(x.Person.Fix))
		}
	}
	fmt.Fprintln(w)
}

// Annotate marks the run with each problem, in the form GitHub reads.
func Annotate(w io.Writer, r *form.Report) {
	esc := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	for _, x := range problems(r) {
		what := "was turned away"
		if x.Verdict == form.Altered {
			what = "was let in under the wrong details"
		}
		fmt.Fprintf(w, "::error title=%s::%s\n", x.Person.ID, esc.Replace(fmt.Sprintf("%s %s. %s %s", x.Person.Who, what, said(x), x.Person.Fix)))
	}
}
