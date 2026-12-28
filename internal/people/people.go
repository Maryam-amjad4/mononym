// Package people holds the cast: invented people whose details are ordinary
// where they live and are refused by a great many forms.
//
// Each one differs from the plain baseline in a single respect, so when a form
// turns someone away there is no doubt about why.
package people

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

//go:embed people.json
var raw []byte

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
)

// Kinds lists everything a form field can be mapped to.
var Kinds = []Kind{Given, Family, Full, Email, Phone, Address, City, Region, Postcode, Country, Birthday}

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

// All returns the cast with every field filled in. The first is the baseline.
func All() []Person { return load(time.Now()) }

func load(now time.Time) []Person {
	var list []Person
	if err := json.Unmarshal(raw, &list); err != nil {
		panic("people.json: " + err.Error())
	}
	base := list[0].Fields
	for i := range list {
		p := &list[i]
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
		if i == 0 {
			continue
		}
		for _, k := range Kinds {
			if _, ok := p.Fields[k]; ok {
				p.Differs = append(p.Differs, k)
			} else if v, ok := base[k]; ok {
				p.Fields[k] = v
			}
		}
	}
	return list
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
	return strings.ReplaceAll(p.Fields[k], "{n}", unique)
}

// Relevant reports whether a form that asks for these things could tell this
// person apart from the baseline.
func (p Person) Relevant(asked map[Kind]bool) bool {
	for _, k := range p.Differs {
		if asked[k] || asked[Full] && (k == Given || k == Family) {
			// A form that does not ask for a country cannot be expected to
			// cope with an address from another one.
			if asked[Country] || !contains(p.Differs, Country) {
				return true
			}
		}
	}
	return false
}

func contains(ks []Kind, k Kind) bool {
	for _, x := range ks {
		if x == k {
			return true
		}
	}
	return false
}
