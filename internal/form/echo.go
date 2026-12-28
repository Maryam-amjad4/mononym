package form

import "strings"

// echo remembers where the baseline's name appeared on the page, so that
// whatever sits in the same place for someone else can be compared with what
// they typed.
type echo struct {
	order         int // which spelling of the name was shown
	before, after string
}

const window = 24

func (o *outcome) context() *echo {
	for i, name := range o.names {
		at := strings.Index(o.shown, name)
		if at < 0 {
			continue
		}
		return &echo{
			order:  i,
			before: lastRunes(line(o.shown[:at], true), window),
			after:  firstRunes(line(o.shown[at+len(name):], false), window),
		}
	}
	return nil
}

// line keeps the part of s on the same line as the name.
func line(s string, before bool) string {
	if before {
		return s[strings.LastIndex(s, "\n")+1:]
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func lastRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[len(r)-n:]
	}
	return string(r)
}

func firstRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// extract returns what the page shows where the name should be.
func (e *echo) extract(text string) (string, bool) {
	if strings.TrimSpace(e.before) == "" && strings.TrimSpace(e.after) == "" {
		return "", false // nothing around the name to recognise the spot by
	}
	for _, l := range strings.Split(text, "\n") {
		start := strings.Index(l, e.before)
		if start < 0 {
			continue
		}
		rest := l[start+len(e.before):]
		if e.after == "" {
			return strings.TrimSpace(rest), true
		}
		if end := strings.Index(rest, e.after); end >= 0 {
			return strings.TrimSpace(rest[:end]), true
		}
	}
	return "", false
}
