package form

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/navingamage/mononym/internal/chrome"
	"github.com/navingamage/mononym/internal/demo"
)

func demos(t *testing.T) *demo.Server {
	t.Helper()
	if _, err := chrome.Find(); err != nil {
		t.Skip(err)
	}
	s, err := demo.Start()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func dump(t *testing.T, r *Report) {
	for _, x := range r.Results {
		t.Logf("%-18s %-9s %s %v typed=%q kept=%q", x.Person.ID, x.Verdict, x.Where, x.Messages, x.Typed, x.Kept)
	}
}

func TestStrictForm(t *testing.T) {
	t.Parallel()
	r, err := Run(Options{URL: demos(t).Strict})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Verdict{
		"one-name": Refused, "apostrophe": Altered, "curly-apostrophe": Refused, "hyphen": Altered,
		"spaces": Altered, "particle": Altered, "inner-capital": Altered, "accents": Accepted,
		"vietnamese": Refused, "okina": Refused, "chinese": Refused, "arabic": Refused,
		"one-letter": Refused, "long": Altered, "null": Refused, "filter": Refused, "same-twice": Refused,
		"full-stop": Accepted, "no-postcode": Refused, "letters-postcode": Refused, "no-house-number": Refused,
		"foreign-phone": Refused, "no-phone": Refused, "very-old": Refused, "leap-day": Accepted,
		"plus-email": Refused, "long-domain": Refused,
	}
	for _, x := range r.Results {
		if x.Verdict != want[x.Person.ID] {
			t.Errorf("%s = %s, want %s", x.Person.ID, x.Verdict, want[x.Person.ID])
		}
		if x.Verdict == Refused && len(x.Messages) == 0 {
			t.Errorf("%s was refused with no reason recorded", x.Person.ID)
		}
	}
	for _, x := range r.Results {
		if x.Person.ID == "spaces" && !strings.Contains(x.Person.Fix, "capitals") {
			t.Errorf("only the capitals changed, but the advice was %q", x.Person.Fix)
		}
		if x.Person.ID == "no-postcode" && (len(x.Messages) != 2 || x.Messages[0].Field != "State or province") {
			t.Errorf("the menu's label is wrong: %q", x.Messages)
		}
	}
	if t.Failed() {
		dump(t, r)
	}
}

// The form that makes no assumptions has to let everybody in, or the tool is
// asking for the impossible.
func TestKindForm(t *testing.T) {
	t.Parallel()
	r, err := Run(Options{URL: demos(t).Kind})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range r.Results {
		if x.Verdict != Accepted {
			t.Errorf("%s = %s", x.Person.ID, x.Verdict)
		}
	}
	if !r.Echoed {
		t.Error("the name is shown back, and that was missed")
	}
	if t.Failed() {
		dump(t, r)
	}
}

// Many forms never reload. This one posts JSON and swaps the page itself.
func TestScriptedForm(t *testing.T) {
	t.Parallel()
	demos(t) // for the browser check
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if strings.Contains(r.FormValue("n"), "'") {
				w.WriteHeader(500)
				return
			}
			fmt.Fprint(w, "ok")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<title>Join</title><div id="app"><input id="who" placeholder="Your name"><button onclick="go()">Join</button><p id="out"></p></div><script>
async function go() {
  const res = await fetch('/', {method: 'POST', body: new URLSearchParams({n: who.value})});
  out.textContent = res.ok ? 'Thanks ' + who.value.slice(0, 40) + ', see you soon' : 'Something went wrong';
}</script>`)
	}))
	defer srv.Close()
	r, err := Run(Options{URL: srv.URL, Only: []string{"one-name", "apostrophe", "long", "no-phone"}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Verdict{"one-name": Accepted, "apostrophe": Refused, "long": Altered, "no-phone": Skipped}
	for _, x := range r.Results {
		if x.Verdict != want[x.Person.ID] {
			t.Errorf("%s = %s, want %s", x.Person.ID, x.Verdict, want[x.Person.ID])
		}
		if x.Person.ID == "apostrophe" && !strings.Contains(x.Where, "500") {
			t.Errorf("the server error was not noticed: %q", x.Where)
		}
	}
	if t.Failed() {
		dump(t, r)
	}
}

func TestBaselineMustSucceed(t *testing.T) {
	t.Parallel()
	demos(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		msg := ""
		if r.Method == http.MethodPost {
			msg = `<p class="error">Closed for the holidays</p>`
		}
		fmt.Fprint(w, msg+`<form method="post"><label>Name <input name="name"></label><button>Go</button></form>`)
	}))
	defer srv.Close()
	_, err := Run(Options{URL: srv.URL})
	if err == nil || !strings.Contains(err.Error(), "Closed for the holidays") {
		t.Errorf("err = %v", err)
	}
}

func TestEcho(t *testing.T) {
	base := &outcome{names: []string{"Anna Smith", "Smith, Anna"}, shown: "Home\nSigned in as Smith, Anna (member)\nBye"}
	e := base.context()
	if e == nil || e.order != 1 {
		t.Fatalf("context = %+v", e)
	}
	got, ok := e.extract("Home\nSigned in as O\\'Brien, Nora (member)\nBye")
	if !ok || got != `O\'Brien, Nora` {
		t.Errorf("extract = %q, %v", got, ok)
	}
	if _, ok := (&echo{}).extract("anything"); ok {
		t.Error("a name with nothing around it cannot be located")
	}
}
