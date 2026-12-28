// Command mononym finds out which real people a web form turns away.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"text/tabwriter"
	"time"

	"github.com/navingamage/mononym/internal/demo"
	"github.com/navingamage/mononym/internal/form"
	"github.com/navingamage/mononym/internal/people"
	"github.com/navingamage/mononym/internal/report"
)

// Version is set at build time.
var Version = "dev"

const usage = `mononym finds out which real people your form turns away.

  mononym check <url>    submit the form as each person and report what happened
  mononym fields <url>   show how the form would be filled in, and submit nothing
  mononym people         list the cast (--json for test fixtures)
  mononym demo           try it on two built-in forms
  mononym version

Flags for check:
  --submit-to <host>       allow a host that is not on this machine or network
  --field <kind>=<css>     correct a field that was guessed wrong, repeatable
  --form <css>             which form, when the page has several
  --success <text>         text that appears only when a submission worked
  --show <url>             a page that displays the saved name, opened afterwards
  --only <id,id>           try only some of the cast
  --workers <n>            submissions at a time (default 4)
  --timeout <time>         longest wait for any one page (default 20s)
  --json                   print the report as JSON

Field kinds: given family full email phone address city region postcode country
birthday

Exit status: 0 everyone got in, 1 someone did not, 2 the check could not run.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(errw, usage)
		return 2
	}
	switch args[0] {
	case "check":
		return check(args[1:], out, errw, false)
	case "fields":
		return check(args[1:], out, errw, true)
	case "people":
		return cast(args[1:], out)
	case "demo":
		return runDemo(out, errw)
	case "version", "--version":
		fmt.Fprintln(out, Version)
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return 0
	}
	fmt.Fprintf(errw, "mononym: unknown command %q, try: mononym help\n", args[0])
	return 2
}

type mapping map[people.Kind]string

func (m mapping) String() string { return "" }

func (m mapping) Set(s string) error {
	kind, selector, ok := strings.Cut(s, "=")
	if !ok || selector == "" {
		return errors.New("write it as kind=selector, for example given=#fname")
	}
	if !slices.Contains(people.Kinds, people.Kind(kind)) {
		return fmt.Errorf("%q is not a kind of field", kind)
	}
	m[people.Kind(kind)] = selector
	return nil
}

func check(args []string, out, errw io.Writer, dry bool) int {
	fail := func(err error) int {
		fmt.Fprintln(errw, "mononym:", err)
		return 2
	}
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(errw)
	fs.Usage = func() { fmt.Fprint(errw, usage) }
	o := form.Options{Map: mapping{}}
	fs.Var(mapping(o.Map), "field", "")
	fs.StringVar(&o.Form, "form", "", "")
	fs.StringVar(&o.Success, "success", "", "")
	fs.StringVar(&o.Show, "show", "", "")
	fs.IntVar(&o.Workers, "workers", 4, "")
	fs.DurationVar(&o.Browser.Timeout, "timeout", 20*time.Second, "")
	only := fs.String("only", "", "")
	allowed := fs.String("submit-to", "", "")
	asJSON := fs.Bool("json", false, "")

	// The flag package stops at the first plain argument. People put the
	// address first, so carry on after it.
	var urls []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		urls = append(urls, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(urls) != 1 {
		return fail(errors.New("give the address of one page with a form on it"))
	}
	o.URL = urls[0]
	if !strings.Contains(o.URL, "://") {
		o.URL = "http://" + o.URL
	}
	if *only != "" {
		o.Only = strings.Split(*only, ",")
	}

	if dry {
		fields, err := form.Fields(o)
		if err != nil {
			return fail(err)
		}
		printFields(out, fields)
		return 0
	}
	if err := permitted(o.URL, *allowed); err != nil {
		return fail(err)
	}
	if isTerminal(errw) {
		var n atomic.Int32
		total := len(people.All()) - 1
		if len(o.Only) > 0 {
			total = len(o.Only)
		}
		o.Done = func(form.Result) { fmt.Fprintf(errw, "\r\x1b[K  %d of %d people...", n.Add(1), total) }
	}
	r, err := form.Run(o)
	if o.Done != nil {
		fmt.Fprint(errw, "\r\x1b[K")
	}
	if err != nil {
		return fail(err)
	}
	if *asJSON {
		writeJSON(out, r)
	} else {
		report.Text(out, r, isTerminal(out))
	}
	if report.Count(r, form.Refused)+report.Count(r, form.Altered) > 0 {
		return 1
	}
	return 0
}

// permitted stops this from filling a stranger's database with invented people.
// It really submits the form, once for each of them.
func permitted(raw, allowed string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".test") || host == strings.ToLower(allowed) {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		return nil
	}
	return fmt.Errorf("this submits the form about %d times, and %s is not on this machine or network\n  if it is a test copy that you run, add --submit-to %s", len(people.All()), host, host)
}

func printFields(out io.Writer, fields []form.Field) {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "LABEL\tINPUT\tFILLED WITH\tREQUIRED")
	for _, f := range fields {
		kind := string(f.Kind)
		if kind == "" {
			kind = "a placeholder"
			if !f.Required && f.Type != "password" {
				kind = "nothing"
			}
		}
		need := ""
		if f.Required {
			need = "yes"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", f.Label, f.Type, kind, need)
	}
	w.Flush()
}

func cast(args []string, out io.Writer) int {
	all := people.All()
	if slices.Contains(args, "--json") {
		// Ready to use as fixtures, so the placeholders are filled in.
		for i := range all {
			for k := range all[i].Fields {
				all[i].Fields[k] = strings.SplitN(all[i].Value(k, "1"), "|", 2)[0]
			}
			all[i].Fields[people.Full] = all[i].Value(people.Full, "1")
		}
		writeJSON(out, all)
		return 0
	}
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tASSUMPTION THEY BREAK\tWHO")
	for _, p := range all[1:] {
		fmt.Fprintf(w, "%s\t%s\t%s\n", p.ID, p.Assumption, p.Who)
	}
	w.Flush()
	return 0
}

func runDemo(out, errw io.Writer) int {
	s, err := demo.Start()
	if err != nil {
		fmt.Fprintln(errw, "mononym:", err)
		return 2
	}
	defer s.Close()
	forms := []struct{ name, url string }{
		{"a form with the usual assumptions", s.Strict}, {"the same form without them", s.Kind},
	}
	reports := make([]*form.Report, len(forms))
	errs := make([]error, len(forms))
	var wg sync.WaitGroup
	for i, f := range forms {
		wg.Go(func() { reports[i], errs[i] = form.Run(form.Options{URL: f.url}) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		fmt.Fprintln(errw, "mononym:", err)
		return 2
	}
	for i, r := range reports {
		r.URL = forms[i].name
		report.Text(out, r, isTerminal(out))
	}
	return 0
}

func writeJSON(out io.Writer, v any) {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	enc.Encode(v)
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}
