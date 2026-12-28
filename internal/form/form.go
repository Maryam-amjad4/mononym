// Package form fills in a web form as each member of the cast and works out
// what happened to them.
package form

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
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
}

// Field is one input on the form.
type Field struct {
	Index    int         `json:"index"`
	Kind     people.Kind `json:"kind"`
	Type     string      `json:"type"`
	Label    string      `json:"label"`
	Name     string      `json:"name"`
	Required bool        `json:"required"`
}

// Report is the outcome for the whole cast.
type Report struct {
	URL     string   `json:"url"`
	Fields  []Field  `json:"fields"`
	Results []Result `json:"results"`
	// Echoed is false when the site never shows a name back, which means a
	// name that was stored wrongly would go unnoticed.
	Echoed bool `json:"echoed"`
}

// Options says which form to test and how.
type Options struct {
	URL     string
	Form    string                 // selector for the form, guessed when empty
	Map     map[people.Kind]string // selectors for fields that are guessed wrong
	Success string                 // text that only a successful submission shows
	Show    string                 // page to open afterwards that displays the name
	Only    []string
	Workers int
	Browser chrome.Options
	Done    func(Result)
}

// Run submits the form once for each person.
func Run(o Options) (*Report, error) {
	if o.Workers < 1 {
		o.Workers = 4
	}
	b, err := chrome.Launch(o.Browser)
	if err != nil {
		return nil, err
	}
	defer b.Close()

	cast := people.All()
	run := &runner{o: o, b: b, token: fmt.Sprintf("%x", time.Now().UnixMilli()%0xffffff)}
	r := &Report{URL: o.URL}

	// The plain person goes first and alone. What happens to her is what
	// success looks like, and if she cannot get in then nothing else would mean
	// anything.
	base, err := run.submit(cast[0], 0)
	if err != nil {
		return nil, err
	}
	r.Fields = base.fields
	if why := base.refusal(nil, o.Success); why != "" {
		msg := fmt.Sprintf("even %s could not get through (%s)", cast[0].Who, why)
		for _, m := range base.state.Messages {
			msg += "\n  the form said: " + strings.TrimSpace(m.Field+" "+m.Text)
		}
		return nil, errors.New(msg + "\n  check the field mapping with `mononym fields`, and see --field and --success")
	}
	if o.Success == "" && base.ambiguous() {
		return nil, errors.New("the page looks the same after submitting as before, so success cannot be told from failure\n  pass --success with some text that only appears when it worked")
	}
	r.Echoed = base.context() != nil

	asked := map[people.Kind]bool{}
	for _, f := range base.fields {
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
				if out, err := run.submit(p, i+1); err != nil {
					res.Error = err.Error()
				} else {
					res = out.judge(p, base, o.Success)
				}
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
	if err := p.Goto(o.URL); err != nil {
		return nil, err
	}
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
}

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
		return nil, errors.New("no form asking about a person was found on that page")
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

var digits = regexp.MustCompile(`\d+`)

func (r *runner) submit(who people.Person, n int) (*outcome, error) {
	ctx, err := r.b.NewContext()
	if err != nil {
		return nil, err
	}
	defer ctx.Close()
	p, err := ctx.NewPage()
	if err != nil {
		return nil, err
	}
	net := watch(p)
	if err := p.Goto(r.o.URL); err != nil {
		return nil, err
	}
	net.quiet(8 * time.Second)
	fields, err := r.detect(p)
	if err != nil {
		return nil, err
	}
	out := &outcome{person: who, fields: fields}
	if err := p.Eval("("+stateJS+")()", &out.before); err != nil {
		return nil, err
	}
	if err := r.fill(p, out, fmt.Sprintf("%s.%d", r.token, n)); err != nil {
		return nil, err
	}

	net.reset()
	if err := p.Eval("window.__submit ? window.__submit.click() : window.__form.requestSubmit()", nil); err != nil {
		return nil, err
	}
	net.quiet(12 * time.Second)
	if err := p.Eval("("+stateJS+")()", &out.state); err != nil {
		return nil, err
	}
	out.status, out.sent = net.result()
	out.shown = out.state.Text
	if r.o.Show != "" {
		if err := p.Goto(r.o.Show); err != nil {
			return nil, err
		}
		net.quiet(8 * time.Second)
		if err := p.Eval("document.body.innerText", &out.shown); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r *runner) fill(p *chrome.Page, out *outcome, unique string) error {
	set := func(i int, v any) (ok bool, err error) {
		b, _ := json.Marshal(v)
		err = p.Eval(fmt.Sprintf("(%s)(%d, %s)", fillJS, i, b), &ok)
		return ok, err
	}
	radios := map[string]bool{}
	hasFull := false
	for _, f := range out.fields {
		hasFull = hasFull || f.Kind == people.Full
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
				value = t.Format("01/02/2006")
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
	return o.state.Form && o.state.Path == o.before.Path && strings.TrimSpace(o.state.Text) == strings.TrimSpace(o.before.Text)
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
		if strings.Contains(o.state.Text, success) {
			return ""
		}
	} else if base == nil {
		if len(fresh(o.state.Messages, o.before.Messages)) == 0 {
			return ""
		}
	} else {
		samePath := digits.ReplaceAllString(o.state.Path, "#") == digits.ReplaceAllString(base.state.Path, "#")
		sameForm := o.state.Form == base.state.Form
		if samePath && sameForm && len(fresh(o.state.Messages, base.state.Messages)) == 0 {
			return ""
		}
	}
	if !o.sent {
		return "the browser, before anything was sent"
	}
	return "the server"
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

func (o *outcome) judge(p people.Person, base *outcome, success string) Result {
	res := Result{Person: p, Verdict: Accepted}
	if why := o.refusal(base, success); why != "" {
		res.Verdict = Refused
		res.Where = why
		res.Messages = append(o.missing, fresh(o.state.Messages, base.state.Messages)...)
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
