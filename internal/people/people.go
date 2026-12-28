// Package people holds the cast: invented people whose details are ordinary
// where they live and are refused by a great many forms.
//
// Each one differs from the plain baseline in a single respect, so when a form
// turns someone away there is no doubt about why.
package people

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

//go:embed people.json
var raw []byte

//go:embed places.json
var rawPlaces []byte

// Kind is a piece of information a form can ask for.
type Kind string

const (
	Given    Kind = "given"
	Family   Kind = "family"
	Full     Kind = "full" // made from the two above, never stored
	Email    Kind = "email"
	Phone    Kind = "phone"
	Address  Kind = "address"
	City     Kind = "city"
	Region   Kind = "region"
	Postcode Kind = "postcode"
	Country  Kind = "country"
	Birthday Kind = "birthday"

	// Parts of the birthday, for forms that ask in separate boxes.
	Day   Kind = "day"
	Month Kind = "month"
	Year  Kind = "year"
)

// Kinds lists everything a form field can be mapped to.
var Kinds = []Kind{Given, Family, Full, Email, Phone, Address, City, Region, Postcode, Country, Birthday, Day, Month, Year}

// Person is one member of the cast.
type Person struct {
	ID         string          `json:"id"`
	Who        string          `json:"who"`
	Assumption string          `json:"assumption,omitempty"`
	Fix        string          `json:"fix,omitempty"`
	Fields     map[Kind]string `json:"fields"`

	// Differs lists what sets this person apart from the baseline.
	Differs []Kind `json:"differs,omitempty"`
}

var ageMark = regexp.MustCompile(`\{age:(\d{4}-\d{2}-\d{2})\}`)

// Place is where the baseline person lives, so that a form for one country is
// not tried with an address from another.
type Place struct {
	Dates  string          `json:"dates"` // how a date is written there
	Fields map[Kind]string `json:"fields"`
}

// Places returns every place the cast can start from, by country code.
func Places() map[string]Place {
	var out map[string]Place
	if err := json.Unmarshal(rawPlaces, &out); err != nil {
		panic("places.json: " + err.Error())
	}
	return out
}

// All returns the cast with every field filled in. The first is the baseline.
func All() []Person {
	list, err := Cast("US", nil)
	if err != nil {
		panic(err)
	}
	return list
}

// Cast returns the people for a form in one country, with any extra ones added.
// An extra person called plain replaces details of the baseline.
func Cast(country string, extra []byte) ([]Person, error) { return load(time.Now(), country, extra) }

func load(now time.Time, country string, extra []byte) ([]Person, error) {
	var list []Person
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("people.json: %w", err)
	}
	place, ok := Places()[strings.ToUpper(country)]
	if !ok {
		return nil, fmt.Errorf("there is nobody in %q, choose from: %s", country, strings.Join(slices.Sorted(maps.Keys(Places())), " "))
	}
	base := list[0].Fields
	maps.Copy(base, place.Fields)
	if len(extra) > 0 {
		more, err := read(extra)
		if err != nil {
			return nil, err
		}
		for _, p := range more {
			if p.ID == list[0].ID {
				maps.Copy(base, p.Fields)
				if p.Who != "" {
					list[0].Who = p.Who
				}
				continue
			}
			if slices.ContainsFunc(list, func(q Person) bool { return q.ID == p.ID }) {
				return nil, fmt.Errorf("there are two people called %q", p.ID)
			}
			list = append(list, p)
		}
	}
	out := list[:1]
	for _, p := range list[1:] {
		p.Who = ageMark.ReplaceAllStringFunc(p.Who, func(m string) string {
			born, err := time.Parse("2006-01-02", ageMark.FindStringSubmatch(m)[1])
			if err != nil {
				panic(err)
			}
			age := now.Year() - born.Year()
			if now.Month() < born.Month() || now.Month() == born.Month() && now.Day() < born.Day() {
				age--
			}
			return fmt.Sprint(age)
		})
		for _, k := range Kinds {
			v, own := p.Fields[k]
			if own && v != base[k] {
				p.Differs = append(p.Differs, k)
			} else if v, ok := base[k]; ok && !own {
				p.Fields[k] = v
			}
		}
		// Where everyone's postcode has letters, that sets nobody apart.
		if len(p.Differs) > 0 {
			out = append(out, p)
		}
	}
	return out, nil
}

// read checks a file of extra people, since a slip in one would otherwise show
// up as a strange result.
func read(extra []byte) ([]Person, error) {
	var more []Person
	d := json.NewDecoder(bytes.NewReader(extra))
	d.DisallowUnknownFields()
	if err := d.Decode(&more); err != nil {
		return nil, err
	}
	for i, p := range more {
		switch {
		case p.ID == "":
			return nil, fmt.Errorf("person %d has no id", i+1)
		case len(p.Fields) == 0:
			return nil, fmt.Errorf("%s has no fields to set them apart", p.ID)
		}
		for k, v := range p.Fields {
			if !slices.Contains(Kinds, k) || k == Full || k == Day || k == Month || k == Year {
				return nil, fmt.Errorf("%s has a field called %q, which is not one of the details a person has", p.ID, k)
			}
			if k == Birthday {
				if _, err := time.Parse("2006-01-02", v); err != nil {
					return nil, fmt.Errorf("%s was born on %q: write it as 1988-06-14", p.ID, v)
				}
			}
		}
		if p.Who == "" {
			more[i].Who = p.ID
		}
	}
	return more, nil
}

// Value is what this person would type into a field. unique goes into the email
// address, so that no two sign-ups collide.
func (p Person) Value(k Kind, unique string) string {
	if k == Full {
		if p.Fields[Family] == "" {
			return p.Fields[Given]
		}
		// Chinese names put the family first and have no space.
		if r := []rune(p.Fields[Family]); r[0] >= 0x4E00 && r[0] <= 0x9FFF {
			return p.Fields[Family] + p.Fields[Given]
		}
		if p.ID == "vietnamese" {
			return p.Fields[Family] + " " + p.Fields[Given]
		}
		return p.Fields[Given] + " " + p.Fields[Family]
	}
	if k == Day || k == Month || k == Year {
		// Every way a menu might write it. A text box gets the second.
		born, err := time.Parse("2006-01-02", p.Fields[Birthday])
		if err != nil {
			return ""
		}
		switch k {
		case Day:
			return born.Format("2|02")
		case Month:
			return born.Format("1|01|January|Jan")
		}
		return born.Format("2006|2006")
	}
	return strings.ReplaceAll(p.Fields[k], "{n}", unique)
}

// Relevant reports whether a form that asks for these things could tell this
// person apart from the baseline.
func (p Person) Relevant(asked map[Kind]bool) bool {
	for _, k := range p.Differs {
		if k == Birthday && asked[Year] {
			return true
		}
		if asked[k] || asked[Full] && (k == Given || k == Family) {
			// A form that does not ask for a country cannot be expected to
			// cope with an address from another one.
			if asked[Country] || !slices.Contains(p.Differs, Country) {
				return true
			}
		}
	}
	return false
}
