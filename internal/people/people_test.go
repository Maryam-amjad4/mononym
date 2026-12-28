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
			if _, ok := p.Fields[k]; !ok && k != Full {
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
		for _, p := range load(now) {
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
