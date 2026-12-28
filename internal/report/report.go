// Package report prints who got in and who did not.
package report

import (
	"fmt"
	"io"
	"strings"

	"github.com/navingamage/mononym/internal/form"
)

// Count returns how many people met a given verdict, leaving out those who are
// known about.
func Count(r *form.Report, v form.Verdict) int {
	n := 0
	for _, x := range r.Results {
		if x.Verdict == v && !x.Allowed {
			n++
		}
	}
	return n
}

// Text writes the report for a person to read.
func Text(w io.Writer, r *form.Report, colour bool) {
	paint := func(code, s string) string {
		if !colour {
			return s
		}
		return code + s + "\x1b[0m"
	}
	const red, yellow, dim, bold = "\x1b[31m", "\x1b[33m", "\x1b[2m", "\x1b[1m"

	fmt.Fprintf(w, "\n%s\n", paint(bold, r.URL))
	section := func(v form.Verdict, title, code, mark string) {
		if Count(r, v) == 0 {
			return
		}
		fmt.Fprintf(w, "\n%s\n", paint(bold, title))
		for _, x := range r.Results {
			if x.Verdict != v || x.Allowed {
				continue
			}
			fmt.Fprintf(w, "\n  %s %s\n", paint(code, mark), x.Person.Who)
			for _, m := range x.Messages {
				said := m.Text
				if m.Field != "" {
					said = m.Field + ": " + m.Text
				}
				fmt.Fprintf(w, "      %s\n", paint(dim, said))
			}
			if x.Kept != "" || x.Typed != "" {
				fmt.Fprintf(w, "      %s\n", paint(dim, fmt.Sprintf("typed  %s", x.Typed)))
				kept := x.Kept
				if kept == "" {
					kept = "(nothing)"
				}
				fmt.Fprintf(w, "      %s\n", paint(dim, fmt.Sprintf("shown  %s", kept)))
			}
			if v == form.Refused {
				fmt.Fprintf(w, "      %s\n", paint(dim, "stopped by "+x.Where))
			}
			fmt.Fprintf(w, "    assumed: %s\n", wrap(x.Person.Assumption, 13))
			fmt.Fprintf(w, "    → %s\n", wrap(x.Person.Fix, 6))
		}
	}
	section(form.Refused, "Turned away", red, "✗")
	section(form.Altered, "Let in under the wrong details", yellow, "!")

	var in, skipped, known []string
	for _, x := range r.Results {
		if x.Allowed {
			known = append(known, x.Person.ID)
		}
		switch x.Verdict {
		case form.Accepted:
			in = append(in, x.Person.ID)
		case form.Skipped:
			skipped = append(skipped, x.Person.ID)
		}
	}
	if len(in) > 0 {
		fmt.Fprintf(w, "\n%s\n  %s\n", paint(bold, "Let in"), list(in))
	}
	if len(known) > 0 {
		fmt.Fprintf(w, "\n%s\n  %s\n", paint(bold, "Refused or misnamed, and already known about"), list(known))
	}
	if len(skipped) > 0 {
		fmt.Fprintf(w, "\n%s\n  %s\n", paint(bold, "Not tried, because the form never asks"), list(skipped))
	}
	if r.More {
		fmt.Fprintf(w, "\n  Another form follows this one. Use --steps to carry on through it.\n")
	}
	if !r.Echoed {
		fmt.Fprintf(w, "\n  The site never showed a name back, so names that were stored wrongly would\n  not be noticed. Use --show with a page that displays the name.\n")
	}
	fmt.Fprintf(w, "\n  %s\n\n", Summary(r))
}

// Summary is the one line verdict.
func Summary(r *form.Report) string {
	tried := len(r.Results) - Count(r, form.Skipped)
	refused, altered := Count(r, form.Refused), Count(r, form.Altered)
	if known := len(r.Results) - Count(r, form.Accepted) - Count(r, form.Skipped) - refused - altered; known > 0 {
		return fmt.Sprintf("Of %d people, %d were turned away, %d were let in under the wrong details, and %d more are known about.", tried, refused, altered, known)
	}
	if refused+altered == 0 {
		return fmt.Sprintf("All %d people got in as themselves.", tried)
	}
	return fmt.Sprintf("Of %d people, %d were turned away and %d were let in under the wrong details.", tried, refused, altered)
}

func list(ids []string) string {
	var b strings.Builder
	col := 2
	for i, id := range ids {
		if i > 0 {
			b.WriteString(",")
			if col+2+len(id) > 76 {
				b.WriteString("\n  ")
				col = 2
			} else {
				b.WriteString(" ")
				col += 2
			}
		}
		b.WriteString(id)
		col += len(id)
	}
	return b.String()
}

func wrap(s string, indent int) string {
	const width = 78
	var b strings.Builder
	col := indent
	for i, word := range strings.Fields(s) {
		n := len([]rune(word))
		if i > 0 {
			if col+1+n > width {
				b.WriteString("\n" + strings.Repeat(" ", indent))
				col = indent
			} else {
				b.WriteByte(' ')
				col++
			}
		}
		b.WriteString(word)
		col += n
	}
	return b.String()
}
