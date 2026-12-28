package people

import (
	"testing"
	"time"
)

func TestCastIsComplete(t *testing.T) {
	seen := map[string]bool{}
	for i, p := range All() {
		if seen[p.ID] {
			t.Errorf("%s appears twice", p.ID)
		}
		seen[p.ID] = true
		if p.Who == "" || i > 0 && (p.Assumption == "" || p.Fix == "" || len(p.Differs) == 0) {
			t.Errorf("%s is missing its explanation", p.ID)
		}
		for _, k := range Kinds {
			if p.Value(k, "") == "" && k != Family && k != Phone && k != Region && k != Postcode {
				t.Errorf("%s has no %s", p.ID, k)
			}
		}
	}
}

func TestFullName(t *testing.T) {
	want := map[string]string{
		"plain": "Anna Smith", "one-name": "Suharti", "chinese": "王伟",
		"vietnamese": "Nguyễn Thị Ánh", "particle": "Lucas van der Meer",
	}
	for _, p := range All() {
		if w, ok := want[p.ID]; ok && p.Value(Full, "") != w {
			t.Errorf("%s = %q, want %q", p.ID, p.Value(Full, ""), w)
		}
	}
}

func TestAgeIsWorkedOut(t *testing.T) {
	at := func(date string) string {
		now, _ := time.Parse("2006-01-02", date)
		list, err := load(now, "US", nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range list {
			if p.ID == "very-old" {
				return p.Who
			}
		}
		return ""
	}
	if got := at("2027-03-01"); got != "A woman aged 104" {
		t.Error(got)
	}
	if got := at("2027-03-02"); got != "A woman aged 105" {
		t.Error(got)
	}
}

func TestRelevant(t *testing.T) {
	names := map[Kind]bool{Full: true, Email: true}
	us := map[Kind]bool{Given: true, Family: true, Postcode: true}
	world := map[Kind]bool{Postcode: true, Country: true}
	for _, c := range []struct {
		id    string
		asked map[Kind]bool
		want  bool
	}{
		{"one-name", names, true}, {"no-postcode", names, false}, {"no-postcode", us, false},
		{"no-postcode", world, true}, {"plus-email", names, true}, {"leap-day", world, false},
	} {
		for _, p := range All() {
			if p.ID == c.id && p.Relevant(c.asked) != c.want {
				t.Errorf("%s relevant to %v = %v", c.id, c.asked, !c.want)
			}
		}
	}
}

func TestPlaces(t *testing.T) {
	for code := range Places() {
		list, err := Cast(code, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := list[0].Value(Country, ""); got[:2] != code {
			t.Errorf("%s starts from %s", code, got)
		}
		for _, p := range list[1:] {
			if code == "CA" && p.ID == "letters-postcode" && len(p.Differs) == 0 {
				t.Error("nobody should be the same as the baseline")
			}
		}
	}
	if _, err := Cast("XX", nil); err == nil {
		t.Error("an unknown country was accepted")
	}
}

func TestExtraPeople(t *testing.T) {
	list, err := Cast("GB", []byte(`[
		{"id": "plain", "fields": {"city": "York"}},
		{"id": "welsh", "who": "Llŷr", "assumption": "a", "fix": "f", "fields": {"given": "Llŷr"}}]`))
	if err != nil {
		t.Fatal(err)
	}
	last := list[len(list)-1]
	if last.ID != "welsh" || last.Fields[City] != "York" || last.Fields[Country][:2] != "GB" || len(last.Differs) != 1 {
		t.Errorf("%+v", last)
	}
	for _, bad := range []string{
		`[{"who": "nobody"}]`, `[{"id": "x"}]`, `[{"id": "x", "fields": {"shoe": "9"}}]`, `[{"id": "x", "feilds": {}}]`,
		`[{"id": "null", "fields": {"given": "A"}}]`, `[{"id": "x", "fields": {"birthday": "14/6/88"}}]`,
	} {
		if _, err := Cast("US", []byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestSplitBirthday(t *testing.T) {
	p := Person{Fields: map[Kind]string{Birthday: "1922-03-02"}}
	if d, m, y := p.Value(Day, ""), p.Value(Month, ""), p.Value(Year, ""); d != "2|02" || m != "3|03|March|Mar" || y != "1922|1922" {
		t.Error(d, m, y)
	}
}
