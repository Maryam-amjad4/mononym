// Package demo serves two sign-up forms that ask for the same things. One was
// written with the usual assumptions and the other was not.
package demo

import (
	"fmt"
	"html"
	"net"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Server is the pair of running forms.
type Server struct {
	Strict, Kind string
	close        []func()
}

// Start serves both on this machine only.
func Start() (*Server, error) {
	s := &Server{}
	for _, v := range []struct {
		url *string
		h   http.HandlerFunc
	}{{&s.Strict, strict}, {&s.Kind, kind}} {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			s.Close()
			return nil, err
		}
		srv := &http.Server{Handler: v.h}
		go srv.Serve(l)
		s.close = append(s.close, func() { srv.Close() })
		*v.url = "http://" + l.Addr().String() + "/"
	}
	return s, nil
}

// Close stops both.
func (s *Server) Close() {
	for _, c := range s.close {
		c()
	}
}

const page = `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>%s</title>
<style>body{font:16px/1.5 system-ui;max-width:34rem;margin:2rem auto}label{display:block;margin:.6rem 0}input,select{display:block;font:inherit;padding:.4rem;width:100%%}input[type=checkbox]{display:inline;width:auto}.error{color:#b00020}</style>
</head><body>%s</body></html>`

func send(w http.ResponseWriter, status int, title, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	fmt.Fprintf(w, page, title, body)
}

const strictForm = `<h1>Register with the clinic</h1>%s
<form method="post">
<label>First name <input name="first" required minlength="2" maxlength="20" value=""></label>
<label>Last name <input name="last" required minlength="2" maxlength="20"></label>
<label>Email <input name="mail" required></label>
<label>Phone number <input name="phone" required></label>
<label>Date of birth <input name="dob" type="date" required min="1930-01-01"></label>
<label>Street address <input name="street" required></label>
<label>City <input name="city" required></label>
<label>State or province <select name="state" required><option value="">Choose</option><option>Illinois</option><option>Ontario</option></select></label>
<label>Postcode <input name="zip" required></label>
<label>Country <select name="country" required><option value="">Choose</option><option value="US">United States</option><option value="CA">Canada</option><option value="HK">Hong Kong</option></select></label>
<label><input type="checkbox" name="terms" required> I agree</label>
<button>Register</button>
</form>`

var (
	latinName   = regexp.MustCompile(`^[A-Za-zÀ-ÿ' .-]+$`)
	shortDomain = regexp.MustCompile(`^[\w.]+@[\w.]+\.[a-z]{2,4}$`)
	fiveDigits  = regexp.MustCompile(`^\d{5}$`)
	hasDigit    = regexp.MustCompile(`\d`)
	rude        = regexp.MustCompile(`(?i)cock|dick|shit`)
)

// strict makes the mistakes found in real forms, one check at a time.
func strict(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		send(w, 200, "Register", fmt.Sprintf(strictForm, ""))
		return
	}
	first, last := strings.TrimSpace(r.PostFormValue("first")), strings.TrimSpace(r.PostFormValue("last"))
	phone := regexp.MustCompile(`\D`).ReplaceAllString(strings.TrimPrefix(r.PostFormValue("phone"), "+1"), "")
	problem := ""
	switch {
	case !latinName.MatchString(first) || !latinName.MatchString(last):
		problem = "Please enter a valid name."
	case strings.EqualFold(last, "null"):
		problem = "Last name is required."
	case rude.MatchString(first + last):
		problem = "Please choose a different name."
	case strings.EqualFold(first, last):
		problem = "First and last name cannot be the same."
	case !shortDomain.MatchString(r.PostFormValue("mail")):
		problem = "That email address is not valid."
	case len(phone) != 10:
		problem = "Enter a ten digit phone number."
	case !hasDigit.MatchString(r.PostFormValue("street")):
		problem = "Enter a street number."
	case !fiveDigits.MatchString(r.PostFormValue("zip")):
		problem = "Enter a five digit postcode."
	}
	if problem != "" {
		send(w, 200, "Register", fmt.Sprintf(strictForm, `<p class="error" role="alert">`+problem+`</p>`))
		return
	}
	// An apostrophe is escaped twice and capitals are tidied up.
	name := capitalise(first) + " " + capitalise(last)
	name = strings.ReplaceAll(name, "'", "\\'")
	send(w, 200, "Registered", "<h1>Welcome, "+html.EscapeString(name)+"!</h1><p>You are registered.</p>")
}

func capitalise(s string) string {
	words := strings.Fields(strings.ToLower(s))
	for i, w := range words {
		_, n := utf8.DecodeRuneInString(w)
		words[i] = strings.ToUpper(w[:n]) + w[n:]
	}
	return strings.Join(words, " ")
}

const kindForm = `<h1>Register with the clinic</h1>%s
<form method="post">
<label>Full name, as you would like us to write it <input name="name" autocomplete="name" required maxlength="300"></label>
<label>Email <input name="mail" type="email" autocomplete="email" required></label>
<label>Phone number (optional) <input name="phone" type="tel" autocomplete="tel"></label>
<label>Date of birth <input name="dob" type="date" required></label>
<label>Street address <input name="street" autocomplete="street-address" required></label>
<label>City <input name="city" required></label>
<label>State or province (if you have one) <input name="state" autocomplete="address-level1"></label>
<label>Postcode (if you have one) <input name="zip"></label>
<label>Country <input name="country" autocomplete="country-name" required></label>
<button>Register</button>
</form>`

func kind(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		send(w, 200, "Register", fmt.Sprintf(kindForm, ""))
		return
	}
	name := strings.TrimSpace(r.PostFormValue("name"))
	_, mailErr := mail.ParseAddress(r.PostFormValue("mail"))
	born, dateErr := time.Parse("2006-01-02", r.PostFormValue("dob"))
	if name == "" || mailErr != nil || dateErr != nil || born.After(time.Now()) {
		send(w, 422, "Register", fmt.Sprintf(kindForm, `<p class="error" role="alert">Something is missing.</p>`))
		return
	}
	send(w, 200, "Registered", `<h1>Welcome, <bdi>`+html.EscapeString(name)+`</bdi>!</h1><p>You are registered.</p>`)
}
