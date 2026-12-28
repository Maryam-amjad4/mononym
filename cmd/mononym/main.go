// Command mononym finds out which real people a web form turns away.
package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/signal"
	"runtime/debug"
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

// Version is set at build time. A copy from `go install` knows its own.
var Version = "dev"

const usage = `mononym finds out which real people your form turns away.

  mononym check <url>    submit the form as each person and report what happened
  mononym fields <url>   show how the form would be filled in, and submit nothing
  mononym people         list the cast (--json or --csv for test fixtures)
  mononym demo           try it on two built-in forms
  mononym version

Flags for check and fields:
  --cookie <n=v>           a cookie to arrive with, to get past a sign-in (repeatable)
  --field <kind>=<css>     correct a field that was guessed wrong (repeatable)
  --form <css>             which form, when the page has several
  --timeout <time>         longest wait for any one page (default 20s)
  --json                   print the report as JSON

Flags for check:
  --submit-to <host>       allow a host that is not on this machine or network
  --from <country>         where the ordinary person lives: AU CA DE FR GB IE US
                           (default US)
  --cast <file>            JSON with people of your own to add
  --steps <n>              pages the form is spread over (default 1)
  --dates <pattern>        how to type a birthday when the form does not say,
                           such as dd/mm/yyyy (default: the custom in --from)
  --success <text>         text that appears only when a submission worked
  --show <url>             a page that displays the saved name, opened afterwards
  --only <id,id>           try only some of the cast
  --allow <id,id>          people you know are refused, so they do not fail the check
  --html <file>            also write a report with pictures, to show other people
  --workers <n>            submissions at a time (default 4)

Flags for demo:
  --serve                  only start the two forms, so you can try them yourself

Field kinds: given family full email phone address city region postcode country
birthday day month year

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
		return cast(args[1:], out, errw)
	case "demo":
		fs := flag.NewFlagSet("demo", flag.ContinueOnError)
		serve := fs.Bool("serve", false, "")
		if _, code := parse(fs, args[1:], errw); code >= 0 {
			return code
		}
		if *serve {
			return serveDemo(out, errw)
		}
		return runDemo(out, errw)
	case "version", "--version":
		fmt.Fprintln(out, version())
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
	o := form.Options{Map: mapping{}}
	fs.Var(mapping(o.Map), "field", "")
	fs.StringVar(&o.Form, "form", "", "")
	fs.StringVar(&o.Success, "success", "", "")
	fs.StringVar(&o.Show, "show", "", "")
	fs.IntVar(&o.Workers, "workers", 4, "")
	fs.DurationVar(&o.Browser.Timeout, "timeout", 20*time.Second, "")
	fs.IntVar(&o.Steps, "steps", 1, "")
	fs.StringVar(&o.Dates, "dates", "", "")
	fs.Var((*list)(&o.Cookies), "cookie", "")
	from := fs.String("from", "US", "")
	extra := fs.String("cast", "", "")
	html := fs.String("html", "", "")
	allow := fs.String("allow", "", "")
	only := fs.String("only", "", "")
	allowed := fs.String("submit-to", "", "")
	asJSON := fs.Bool("json", false, "")

	urls, code := parse(fs, args, errw)
	if code >= 0 {
		return code
	}
	if len(urls) != 1 {
		return fail(errors.New("give the address of one page with a form on it"))
	}
	o.URL = urls[0]
	if !strings.Contains(o.URL, "://") {
		o.URL = "http://" + o.URL
	}
	o.Only, o.Allow = ids(*only), ids(*allow)
	o.Pictures = *html != ""
	var err error
	if o.Cast, err = gather(*from, *extra); err != nil {
		return fail(err)
	}
	if o.Dates == "" {
		o.Dates = people.Places()[strings.ToUpper(*from)].Dates
	}

	if dry {
		fields, err := form.Fields(o)
		if err != nil {
			return fail(err)
		}
		if *asJSON {
			writeJSON(out, fields)
			return 0
		}
		printFields(out, fields)
		return 0
	}
	if err := permitted(o.URL, *allowed); err != nil {
		return fail(err)
	}
	if isTerminal(errw) {
		var n atomic.Int32
		total := len(o.Cast) - 1
		if len(o.Only) > 0 {
			total = len(o.Only)
		}
		o.Done = func(form.Result) { fmt.Fprintf(errw, "\r\x1b[K  %d of %d people...", n.Add(1), total) }
	}
	r, err := form.Run(o)
	if o.Done != nil {
		fmt.Fprint(errw, "\r\x1b[K")
	}
	if err == nil && *html != "" {
		err = writeFile(*html, func(w io.Writer) error { return report.HTML(w, r) })
	}
	if err != nil {
		return fail(err)
	}
	if *asJSON {
		writeJSON(out, r)
	} else {
		report.Text(out, r, isTerminal(out))
	}
	onGitHub(errw, func(w io.Writer) { report.Markdown(w, r) }, func() { report.Annotate(errw, r) })
	if report.Count(r, form.Refused)+report.Count(r, form.Altered) > 0 {
		return 1
	}
	return 0
}

func ids(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.ReplaceAll(s, " ", ""), ",")
}

// gather puts the cast together.
func gather(from, extra string) ([]people.Person, error) {
	var more []byte
	if extra != "" {
		var err error
		if more, err = os.ReadFile(extra); err != nil {
			return nil, err
		}
	}
	list, err := people.Cast(from, more)
	if err != nil && extra != "" {
		return nil, fmt.Errorf("%s: %w", extra, err)
	}
	return list, err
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

func cast(args []string, out, errw io.Writer) int {
	fs := flag.NewFlagSet("people", flag.ContinueOnError)
	from := fs.String("from", "US", "")
	extra := fs.String("cast", "", "")
	asJSON := fs.Bool("json", false, "")
	asCSV := fs.Bool("csv", false, "")
	if _, code := parse(fs, args, errw); code >= 0 {
		return code
	}
	all, err := gather(*from, *extra)
	if err != nil {
		fmt.Fprintln(errw, "mononym:", err)
		return 2
	}
	if !*asJSON && !*asCSV {
		w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tASSUMPTION THEY BREAK\tWHO")
		for _, p := range all[1:] {
			fmt.Fprintf(w, "%s\t%s\t%s\n", p.ID, p.Assumption, p.Who)
		}
		w.Flush()
		return 0
	}
	// Ready to use as fixtures, so the placeholders are filled in.
	for i, p := range all {
		filled := map[people.Kind]string{}
		for _, k := range people.Kinds {
			filled[k] = strings.SplitN(p.Value(k, "1"), "|", 2)[0]
		}
		all[i].Fields = filled
	}
	if *asJSON {
		writeJSON(out, all)
		return 0
	}
	w := csv.NewWriter(out)
	header := []string{"id", "who", "assumption"}
	for _, k := range people.Kinds {
		header = append(header, string(k))
	}
	w.Write(header)
	for _, p := range all {
		row := []string{p.ID, p.Who, p.Assumption}
		for _, k := range people.Kinds {
			row = append(row, p.Fields[k])
		}
		w.Write(row)
	}
	w.Flush()
	return 0
}

// list is a flag that can be given more than once.
type list []string

func (l *list) String() string     { return strings.Join(*l, ",") }
func (l *list) Set(v string) error { *l = append(*l, v); return nil }

// parse reads flags wherever they are. The flag package stops at the first
// plain argument, and people put the address first. The int is an exit status,
// or -1 to carry on.
func parse(fs *flag.FlagSet, args []string, errw io.Writer) ([]string, int) {
	fs.SetOutput(errw)
	fs.Usage = func() { fmt.Fprint(errw, usage) }
	var plain []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, 0
			}
			return nil, 2
		}
		if fs.NArg() == 0 {
			return plain, -1
		}
		plain = append(plain, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func writeFile(name string, f func(io.Writer) error) error {
	file, err := os.Create(name)
	if err != nil {
		return err
	}
	if err := f(file); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// onGitHub adds to the summary page of a GitHub Actions run, and marks the run
// with what was found.
func onGitHub(errw io.Writer, summary func(io.Writer), annotate func()) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		return
	}
	annotate()
	name := os.Getenv("GITHUB_STEP_SUMMARY")
	if name == "" {
		return
	}
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(errw, "mononym: could not write the summary:", err)
		return
	}
	defer f.Close()
	summary(f)
}

func version() string {
	if Version == "dev" {
		if b, ok := debug.ReadBuildInfo(); ok && b.Main.Version != "" && b.Main.Version != "(devel)" {
			return b.Main.Version
		}
	}
	return Version
}

func serveDemo(out, errw io.Writer) int {
	s, err := demo.Start()
	if err != nil {
		fmt.Fprintln(errw, "mononym:", err)
		return 2
	}
	defer s.Close()
	fmt.Fprintf(out, "strict  %s  the usual assumptions\nkind    %s  the same form without them\n\nCtrl+C stops them.\n", s.Strict, s.Kind)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop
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
