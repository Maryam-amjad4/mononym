// Package form fills in a web form as each member of the cast and works out
// what happened to them.
package form

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/navingamage/mononym/internal/chrome"
	"github.com/navingamage/mononym/internal/people"
)

//go:embed detect.js
var detectJS string

//go:embed fill.js
var fillJS string

//go:embed state.js
var stateJS string

// Verdict is what the form did to a person.
type Verdict string

const (
	Accepted Verdict = "accepted"
	Refused  Verdict = "refused"
	Altered  Verdict = "altered" // let in, but not under the name they gave
	Skipped  Verdict = "skipped" // the form never asks for what makes them different
)

// Message is something the form said, and the field it was about if known.
type Message struct {
	Field string `json:"field,omitempty"`
	Text  string `json:"text"`
}

// Result is one person's experience.
type Result struct {
	Person   people.Person `json:"person"`
	Verdict  Verdict       `json:"verdict"`
	Where    string        `json:"where,omitempty"` // which layer objected
	Messages []Message     `json:"messages,omitempty"`
	Typed    string        `json:"typed,omitempty"`
	Kept     string        `json:"kept,omitempty"`
	Error    string        `json:"error,omitempty"`
	Allowed  bool          `json:"allowed,omitempty"` // known about, so it does not count
	Picture  []byte        `json:"-"`                 // what they saw, as a JPEG
}

// Field is one input on the form.
type Field struct {
	Index    int         `json:"index"`
	Kind     people.Kind `json:"kind"`
	Type     string      `json:"type"`
	Label    string      `json:"label"`
	Name     string      `json:"name"`
	Required bool        `json:"required"`
	Step     int         `json:"step,omitempty"` // which page of a longer form
	Hint     string      `json:"hint,omitempty"` // what the form says about writing a date
}

// Report is the outcome for the whole cast.
type Report struct {
	URL     string   `json:"url"`
	Fields  []Field  `json:"fields"`
	Results []Result `json:"results"`
	// Echoed is false when the site never shows a name back, which means a
	// name that was stored wrongly would go unnoticed.
	Echoed bool `json:"echoed"`
	// More is true when another form came after the last step tried.
	More bool `json:"more,omitempty"`
}

// Options says which form to test and how.
type Options struct {
	URL      string
	Form     string                 // selector for the form, guessed when empty
	Map      map[people.Kind]string // selectors for fields that are guessed wrong
	Success  string                 // text that only a successful submission shows
	Show     string                 // page to open afterwards that displays the name
	Steps    int                    // pages the form is spread over, 1 when zero
	Dates    string                 // how to type a birthday when the form does not say, such as dd/mm/yyyy
	Cookies  []string               // name=value, to arrive signed in
	Cast     []people.Person        // who to try, everyone when empty
	Only     []string
	Allow    []string // people whose refusal is known about
	Pictures bool     // photograph the page each refused person was left with
	Workers  int
	Browser  chrome.Options
	Done     func(Result)
}

// Run submits the form once for each person.
func Run(o Options) (*Report, error) {
	if o.Workers < 1 {
		o.Workers = 4
	}
	o.Steps = max(o.Steps, 1)
	if o.Dates == "" {
		o.Dates = "mm/dd/yyyy"
	}
	if dateLayout(o.Dates) == "" {
		return nil, fmt.Errorf("%q is not a way of writing a date, try dd/mm/yyyy", o.Dates)
	}
	cast := o.Cast
	if len(cast) == 0 {
		cast = people.All()
	}
	for _, id := range o.Allow {
		if !slices.ContainsFunc(cast[1:], func(p people.Person) bool { return p.ID == id }) {
			return nil, fmt.Errorf("there is nobody called %q, see `mononym people`", id)
		}
	}
	b, err := chrome.Launch(o.Browser)
	if err != nil {
		return nil, err
	}
	defer b.Close()

	run := &runner{o: o, b: b, token: fmt.Sprintf("%x", time.Now().UnixMilli()%0xffffff)}
	r := &Report{URL: o.URL}

	// The plain person goes first and alone. What happens to her is what
	// success looks like, and if she cannot get in then nothing else would mean
	// anything.
	base, more, err := run.submit(cast[0], 0, nil)
	if err != nil {
		return nil, err
	}
	r.More = more
	for i, step := range base {
		for _, f := range step.fields {
			if o.Steps > 1 {
				f.Step = i + 1
			}
			r.Fields = append(r.Fields, f)
		}
		at := ""
		if o.Steps > 1 {
			at = fmt.Sprintf(" at step %d", i+1)
		}
		success := ""
		if i == o.Steps-1 {
			success = o.Success
		}
		if why := step.refusal(nil, success); why != "" {
			msg := fmt.Sprintf("even %s could not get through%s (%s)", cast[0].Who, at, why)
			for _, m := range append(step.missing, step.state.Messages...) {
				msg += "\n  the form said: " + strings.TrimSpace(m.Field+" "+m.Text)
			}
			return nil, errors.New(msg + "\n  check the field mapping with `mononym fields`, and see --field, --from and --success")
		}
		if success != "" {
			continue
		}
		if len(step.said) > 0 {
			return nil, fmt.Errorf("after submitting%s, a box popped up saying %q\n  if that means it worked, pass --success with some of those words", at, step.said[0])
		}
		if i < o.Steps-1 && step.stillAsked() {
			return nil, fmt.Errorf("step %d led back to the same questions, so step %d was never reached", i+1, i+2)
		}
		if step.ambiguous() {
			return nil, fmt.Errorf("the page looks the same after submitting%s as before, so success cannot be told from failure\n  pass --success with some text that only appears when it worked", at)
		}
	}
	if len(base) < o.Steps {
		return nil, fmt.Errorf("the form ended after %d of %d steps", len(base), o.Steps)
	}
	last := base[len(base)-1]
	r.Echoed = last.context() != nil

	asked := map[people.Kind]bool{}
	for _, f := range r.Fields {
		asked[f.Kind] = true
	}
	if len(o.Only) > 0 {
		want := map[string]bool{}
		for _, id := range o.Only {
			want[id] = true
		}
		var kept []people.Person
		for _, p := range cast[1:] {
			if want[p.ID] {
				kept = append(kept, p)
				delete(want, p.ID)
			}
		}
		for id := range want {
			return nil, fmt.Errorf("there is nobody called %q, see `mononym people`", id)
		}
		cast = append(cast[:1:1], kept...)
	}

	results := make([]Result, len(cast)-1)
	slots := make(chan struct{}, o.Workers)
	var wg sync.WaitGroup
	for i, p := range cast[1:] {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			res := Result{Person: p, Verdict: Skipped}
			if p.Relevant(asked) {
				if out, _, err := run.submit(p, i+1, base); err != nil {
					res.Error = err.Error()
				} else {
					res = out.judge(p, base, o.Success)
				}
				res.Allowed = slices.Contains(o.Allow, p.ID) && (res.Verdict == Refused || res.Verdict == Altered)
			}
			results[i] = res
			if o.Done != nil {
				o.Done(res)
			}
		})
	}
	wg.Wait()
	for _, res := range results {
		if res.Error != "" {
			return nil, fmt.Errorf("submitting as %s: %s", res.Person.Who, res.Error)
		}
	}
	r.Results = results
	return r, nil
}

// Fields opens the page and reports how its form would be filled in.
func Fields(o Options) ([]Field, error) {
	b, err := chrome.Launch(o.Browser)
	if err != nil {
		return nil, err
	}
	defer b.Close()
	ctx, err := b.NewContext()
	if err != nil {
		return nil, err
	}
	p, err := ctx.NewPage()
	if err != nil {
		return nil, err
	}
	p.OnDialog(nil)
	if err := p.SetCookies(o.URL, o.Cookies); err != nil {
		return nil, err
	}
	net := watch(p)
	if err := p.Goto(o.URL); err != nil {
		return nil, err
	}
	net.quiet(8 * time.Second)
	return (&runner{o: o, b: b}).detect(p)
}

type runner struct {
	o     Options
	b     *chrome.Browser
	token string
}

type state struct {
	URL      string    `json:"url"`
	Path     string    `json:"path"`
	Form     bool      `json:"form"`
	Text     string    `json:"text"`
	Messages []Message `json:"messages"`
	Asks     []string  `json:"asks"` // every input on show
}

type outcome struct {
	person  people.Person
	fields  []Field
	before  state
	state   state
	shown   string // text of the page that displays the name
	status  int    // worst HTTP status after pressing submit
	sent    bool   // whether anything left the browser
	missing []Message
	trimmed []Message // fields that would not hold what was typed
	names   []string  // the spellings of the name to look for
	said    []string  // words in boxes that popped up
	picture []byte
}

// journey is one person's way through the form, a step at a time. It ends early
// at the step that turned them away.
type journey []*outcome

func (r *runner) detect(p *chrome.Page) ([]Field, error) {
	sel, _ := json.Marshal(r.o.Form)
	var found *struct {
		Submit string  `json:"submit"`
		Fields []Field `json:"fields"`
	}
	if err := p.Eval("("+detectJS+")("+string(sel)+")", &found); err != nil {
		return nil, err
	}
	if found == nil || len(found.Fields) == 0 {
		return nil, errNoForm
	}
	for kind, selector := range r.o.Map {
		q, _ := json.Marshal(selector)
		index := -1
		if err := p.Eval("window.__fields.indexOf(document.querySelector("+string(q)+"))", &index); err != nil {
			return nil, err
		}
		if index < 0 {
			return nil, fmt.Errorf("--field %s=%s does not match an input in the form", kind, selector)
		}
		for i := range found.Fields {
			if found.Fields[i].Kind == kind {
				found.Fields[i].Kind = ""
			}
		}
		found.Fields[index].Kind = kind
	}
	return found.Fields, nil
}

var errNoForm = errors.New("no form asking about a person was found on that page\n  if you have to be signed in to see it, pass --cookie name=value")

var digits = regexp.MustCompile(`\d+`)

// submit takes one person through every step. base is how the baseline got on,
// or nil for the baseline itself. more says whether yet another form follows.
func (r *runner) submit(who people.Person, n int, base journey) (way journey, more bool, err error) {
	ctx, err := r.b.NewContext()
	if err != nil {
		return nil, false, err
	}
	defer ctx.Close()
	p, err := ctx.NewPage()
	if err != nil {
		return nil, false, err
	}
	var mu sync.Mutex
	var said []string
	p.OnDialog(func(kind, text string) {
		mu.Lock()
		defer mu.Unlock()
		if kind != "beforeunload" && strings.TrimSpace(text) != "" {
			said = append(said, strings.TrimSpace(text))
		}
	})
	if err := p.SetCookies(r.o.URL, r.o.Cookies); err != nil {
		return nil, false, err
	}
	net := watch(p)
	if err := p.Goto(r.o.URL); err != nil {
		return nil, false, err
	}
	net.quiet(8 * time.Second)
	unique := fmt.Sprintf("%s.%d", r.token, n)
	for k := range r.o.Steps {
		out := &outcome{person: who}
		if out.fields, err = r.detect(p); err != nil {
			if k > 0 && errors.Is(err, errNoForm) {
				return way, false, nil
			}
			return nil, false, err
		}
		if k > 0 {
			out.names, out.trimmed = way[k-1].names, way[k-1].trimmed
		}
		if err := p.Eval("("+stateJS+")()", &out.before); err != nil {
			return nil, false, err
		}
		if err := r.fill(p, out, unique); err != nil {
			return nil, false, err
		}
		mu.Lock()
		said = nil
		mu.Unlock()
		net.reset()
		if err := p.Eval("window.__submit ? window.__submit.click() : window.__form.requestSubmit()", nil); err != nil {
			return nil, false, err
		}
		net.settle(12*time.Second, func() bool { return refused(p) })
		if err := p.Eval("("+stateJS+")()", &out.state); err != nil {
			return nil, false, err
		}
		mu.Lock()
		out.said = said
		mu.Unlock()
		out.status, out.sent = net.result()
		out.shown = out.state.Text
		way = append(way, out)

		var like *outcome
		if base != nil {
			like = base[k]
			for _, text := range out.said {
				if !slices.Contains(like.said, text) {
					out.state.Messages = append(out.state.Messages, Message{Text: text})
				}
			}
		}
		success := ""
		if k == r.o.Steps-1 {
			success = r.o.Success
		}
		if why := out.refusal(like, success); why != "" {
			if r.o.Pictures && base != nil {
				p.Eval("document.querySelector(':user-invalid,[aria-invalid=true],[role=alert],.error')?.scrollIntoView({block: 'center', behavior: 'instant'})", nil)
				out.picture, _ = p.Picture()
			}
			return way, false, nil
		}
	}
	out := way[len(way)-1]
	if base == nil {
		if next, err := (&runner{b: r.b}).detect(p); err == nil && !sameFields(next, out.fields) {
			// One box is a newsletter or a search. Two is more questions.
			kinds := map[people.Kind]bool{}
			for _, f := range next {
				kinds[f.Kind] = f.Kind != ""
			}
			delete(kinds, "")
			more = len(kinds) > 1
		}
	}
	if r.o.Show != "" {
		if err := p.Goto(r.o.Show); err != nil {
			return nil, false, err
		}
		net.quiet(8 * time.Second)
		if err := p.Eval("document.body.innerText", &out.shown); err != nil {
			return nil, false, err
		}
	}
	if r.o.Pictures && base != nil {
		out.picture, _ = p.Picture()
	}
	return way, more, nil
}

func sameFields(a, b []Field) bool {
	return slices.EqualFunc(a, b, func(x, y Field) bool { return x.Label == y.Label && x.Name == y.Name })
}

var (
	datePart  = regexp.MustCompile(`(?i)\b(d{1,2}|m{1,2}|y{4}|y{2}|j{1,4}|a{4}|t{1,2})([./\- ]+)(d{1,2}|m{1,2}|y{4}|j{1,2}|t{1,2})([./\- ]+)(d{1,2}|y{4}|y{2}|j{4}|j{1,2}|a{4}|t{1,2})\b`)
	dateWords = map[string]string{"d": "02", "m": "01", "y": "2006", "a": "2006", "t": "02"}
)

// dateLayout finds how a form wants a date written, from anything it says such
// as DD/MM/YYYY. German forms write TT.MM.JJJJ and French ones JJ/MM/AAAA.
func dateLayout(hint string) string {
	m := datePart.FindStringSubmatch(hint)
	if m == nil {
		return ""
	}
	out, seen := "", map[string]bool{}
	for i, part := range []string{m[1], m[3], m[5]} {
		word := dateWords[strings.ToLower(part[:1])]
		if strings.EqualFold(part[:1], "j") {
			word = "02"
			if len(part) == 4 {
				word = "2006"
			}
		}
		if len(part) == 2 && word == "2006" {
			word = "06"
		}
		if seen[word] {
			return ""
		}
		seen[word] = true
		out += word
		if i < 2 {
			out += m[2+2*i]
		}
	}
	return out
}

func (r *runner) fill(p *chrome.Page, out *outcome, unique string) error {
	set := func(i int, v any) (ok bool, err error) {
		b, _ := json.Marshal(v)
		err = p.Eval(fmt.Sprintf("(%s)(%d, %s)", fillJS, i, b), &ok)
		return ok, err
	}
	radios := map[string]bool{}
	hasFull, asksName := false, false
	for _, f := range out.fields {
		hasFull = hasFull || f.Kind == people.Full
		asksName = asksName || f.Kind == people.Full || f.Kind == people.Given || f.Kind == people.Family
	}
	for _, f := range out.fields {
		value := ""
		switch {
		case f.Kind != "":
			value = out.person.Value(f.Kind, unique)
		case f.Type == "checkbox" && f.Required, f.Type == "radio" && !radios[f.Name]:
			radios[f.Name] = true
			if _, err := set(f.Index, ""); err != nil {
				return err
			}
			continue
		case f.Type == "checkbox" || f.Type == "radio":
			continue
		case f.Type == "password":
			value = "Correct-horse-7-battery"
		case !f.Required:
			continue
		case f.Type == "select":
			if _, err := set(f.Index, nil); err != nil {
				return err
			}
			continue
		case f.Type == "number":
			value = "1"
		case f.Type == "date":
			value = "2026-01-15"
		case f.Type == "url":
			value = "https://example.com"
		default:
			value = "test"
		}

		switch f.Type {
		case "select":
			ok, err := set(f.Index, value)
			if err != nil {
				return err
			}
			if !ok {
				name := strings.SplitN(value, "|", 3)
				out.missing = append(out.missing, Message{Field: f.Label, Text: name[min(1, len(name)-1)] + " is not on the list"})
			}
			continue
		case "date", "month", "color", "range":
			if _, err := set(f.Index, value); err != nil {
				return err
			}
			continue
		}
		if i := strings.LastIndex(value, "|"); i >= 0 {
			// A text box for a country or region gets the readable name.
			value = strings.Split(value, "|")[1]
		}
		if f.Kind == people.Birthday {
			if t, err := time.Parse("2006-01-02", value); err == nil {
				layout := dateLayout(f.Hint)
				if layout == "" {
					layout = dateLayout(r.o.Dates)
				}
				value = t.Format(layout)
			}
		}
		if value == "" {
			continue
		}
		if err := p.Eval(fmt.Sprintf("(el => { el.focus(); el.select && el.select() })(window.__fields[%d])", f.Index), nil); err != nil {
			return err
		}
		if err := p.Type(value); err != nil {
			return err
		}
		var held string
		if err := p.Eval(fmt.Sprintf("(el => { el.dispatchEvent(new Event('change', {bubbles: true})); el.blur(); return el.value })(window.__fields[%d])", f.Index), &held); err != nil {
			return err
		}
		// Phone and postcode boxes reformat what is typed as a courtesy. For a
		// name, anything but the same characters is a loss.
		if held != value && (f.Kind == people.Given || f.Kind == people.Family || f.Kind == people.Full || f.Kind == people.Email || f.Kind == people.Address) {
			out.trimmed = append(out.trimmed, Message{Field: f.Label, Text: fmt.Sprintf("kept only %q", held)})
		}
	}
	if !asksName && out.names != nil {
		return nil // an earlier step asked
	}
	full := out.person.Value(people.Full, "")
	out.names = []string{full}
	if !hasFull {
		g, fam := out.person.Fields[people.Given], out.person.Fields[people.Family]
		if fam != "" {
			out.names = []string{g + " " + fam, fam + ", " + g, fam + " " + g, fam + g, g}
		}
	}
	return nil
}

// ambiguous is true when nothing visible changed after a submission.
func (o *outcome) ambiguous() bool {
	return o.state.Path == o.before.Path && strings.TrimSpace(o.state.Text) == strings.TrimSpace(o.before.Text)
}

// refusal says which layer turned the submission away, or returns nothing if
// it went through. base is nil for the baseline itself.
func (o *outcome) refusal(base *outcome, success string) string {
	if len(o.missing) > 0 {
		return "the form's own choices"
	}
	if o.status >= 500 {
		return fmt.Sprintf("the server broke, with error %d", o.status)
	}
	if o.status >= 400 {
		return fmt.Sprintf("the server, with error %d", o.status)
	}
	if success != "" {
		if strings.Contains(o.state.Text+"\n"+strings.Join(o.said, "\n"), success) {
			return ""
		}
	} else if base == nil {
		if len(fresh(o.state.Messages, o.before.Messages)) == 0 {
			return ""
		}
	} else {
		samePath := digits.ReplaceAllString(o.state.Path, "#") == digits.ReplaceAllString(base.state.Path, "#")
		sameForm := o.state.Form == base.state.Form
		if stuck := o.stillAsked() && !base.stillAsked() || o.ambiguous() && !base.ambiguous(); !stuck && samePath && sameForm && len(fresh(o.state.Messages, base.state.Messages)) == 0 {
			return ""
		}
	}
	if !o.sent {
		return "the browser, before anything was sent"
	}
	return "the server"
}

// stillAsked is true when submitting led back to the same questions.
func (o *outcome) stillAsked() bool {
	return len(o.before.Asks) > 0 && slices.Equal(o.state.Asks, o.before.Asks)
}

// newLines finds what appeared on a page that is not marked as an error.
func (o *outcome) newLines() []Message {
	before := map[string]bool{}
	for _, l := range strings.Split(o.before.Text, "\n") {
		before[strings.TrimSpace(l)] = true
	}
	var out []Message
	for _, l := range strings.Split(o.state.Text, "\n") {
		if l = strings.TrimSpace(l); l != "" && !before[l] && len([]rune(l)) < 160 && len(out) < 2 {
			out = append(out, Message{Text: l})
		}
	}
	return out
}

func fresh(now, before []Message) []Message {
	var out []Message
	for _, m := range now {
		known := false
		for _, b := range before {
			known = known || b.Text == m.Text
		}
		if !known {
			out = append(out, m)
		}
	}
	return out
}

func (way journey) judge(p people.Person, whole journey, success string) Result {
	o := way[len(way)-1]
	base := whole[len(way)-1]
	if len(way) < len(whole) {
		success = "" // it only shows at the very end
	}
	res := Result{Person: p, Verdict: Accepted}
	if why := o.refusal(base, success); why != "" {
		res.Verdict = Refused
		res.Where = why
		if len(whole) > 1 {
			res.Where += fmt.Sprintf(", at step %d", len(way))
		}
		res.Picture = o.picture
		res.Messages = append(o.missing, fresh(o.state.Messages, base.state.Messages)...)
		if len(res.Messages) == 0 && o.stillAsked() {
			res.Messages = o.newLines()
		}
		return res
	}
	if len(o.trimmed) > 0 {
		res.Verdict = Altered
		res.Where = "the form, while typing"
		res.Messages = o.trimmed
		return res
	}
	if !o.differsInName() {
		return res
	}
	c := base.context()
	if c == nil {
		return res
	}
	want := o.names[min(c.order, len(o.names)-1)] // one name has one spelling
	if strings.Contains(o.shown, want) {
		return res
	}
	kept, ok := c.extract(o.shown)
	if !ok {
		return res
	}
	res.Verdict = Altered
	res.Where = "the site, after accepting it"
	res.Typed, res.Kept = want, kept
	res.Picture = o.picture
	if strings.EqualFold(want, kept) {
		// The spelling survived, so the advice about spelling would mislead.
		res.Person.Assumption = "Capitals in a name can be tidied up"
		res.Person.Fix = "Store and show capitals the way they were typed."
	}
	return res
}

func (o *outcome) differsInName() bool {
	for _, k := range o.person.Differs {
		if k == people.Given || k == people.Family {
			return true
		}
	}
	return false
}
