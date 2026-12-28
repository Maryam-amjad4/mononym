# mononym

Finds out which real people your form turns away.

Suharti has one name, and so do many other people in Indonesia. Your form says
"Last name is required", so she cannot register with the clinic. Nora O'Brien
gets "please enter a valid name". Someone aged 104 finds the year list stops at
1930. Nobody on the team sees any of this, because everyone on the team can
fill the form in.

`mononym` fills in your form in a real browser as 28 invented people and
reports what happened to each of them.

```
Turned away

  ✗ Suharti, from Java, whose passport has a single name
      Last name: Please fill out this field.
      stopped by the browser, before anything was sent
    assumed: Everyone has a family name
    → Make the family name optional, or ask for the whole name in one field.

  ✗ Helen Cockburn
      Please choose a different name.
      stopped by the server
    assumed: A word filter can tell a surname from an insult
    → Do not run names through a word filter.

Let in under the wrong details

  ! Nora O'Brien
      typed  Nora O'Brien
      shown  Nora O\'brien
    assumed: Names contain only letters
    → Allow apostrophes. Injection is prevented by parameterised queries, not by
      refusing punctuation.

  Of 27 people, 18 were turned away and 6 were let in under the wrong details.
```

## Install

```bash
go install github.com/navingamage/mononym/cmd/mononym@latest
```

Go 1.26 or newer, and Chrome, Chromium, Edge or Brave. macOS and Linux; on
Windows, use WSL. There are no other dependencies.

## Use

```bash
mononym demo                               # two built-in forms, nothing to set up
mononym fields localhost:3000/register     # how would it fill my form in?
mononym check localhost:3000/register      # submit it as everyone
```

The first person through is Anna Smith of Springfield, who breaks no
assumptions. What happens to her is what success looks like. Everyone else
differs from her in one respect, so when someone is refused the reason is not in
doubt.

**This really submits the form, once per person.** It refuses any address that
is not on your own machine or network unless you name the host:

```bash
mononym check https://staging.example.org/register --submit-to staging.example.org
```

Point it at a test copy. Email addresses end in `example.com`, which is reserved
and delivers nowhere, except for one that ends in `example.photography`.

### When it guesses wrong

```bash
mononym check localhost:3000/register \
  --field given='#fn' --field family='#ln' \   # correct a field
  --success 'Check your email' \               # text that only success shows
  --show http://localhost:3000/profile \       # where the saved name appears
  --only one-name,apostrophe                   # just these two
```

`--show` matters. A name can be accepted and then stored as `O&#39;Brien`, and
that is only visible on a page that displays it.

In CI, `check` exits 1 if anyone was refused or misnamed. `--json` prints the
report for another program.

## The cast

`mononym people` lists everyone and the assumption each one breaks.
`mononym people --json` prints them with every field filled in, ready to use as
fixtures in unit tests in any language.

They cover single names, apostrophes (straight and curly), hyphens, spaces,
particles, inner capitals, accents, Vietnamese, Hawaiian, Chinese and Arabic
names, one-letter and very long names, surnames that trip null checks and word
filters, addresses with no postcode or no house number, foreign and missing
phone numbers, the very old, leap days, and email addresses that strict patterns
reject.

All of them are invented. [docs/people.md](docs/people.md) says how to add one.

## What it cannot tell you

- **It tests one page.** A form split over several steps needs a check of the
  step that asks for the name.
- **It cannot get past a CAPTCHA or an email confirmation.** Turn those off in
  the copy you test.
- **A form that says nothing looks like a form that worked.** If the page is the
  same before and after, `mononym` stops and asks for `--success`.
- **Being let in is not the same as being well served.** A letter may still be
  printed with boxes where the characters should be.

## How it works

```
detect    autocomplete, then label, then field name  ─▶  what each input wants
fill      real key input, so length limits and scripts that watch typing apply
submit    a fresh browser context each, four at a time
judge     same path, same form state, no new errors as Anna Smith?
compare   what sits where her name was, against what this person typed
```

## Development

```bash
make test    # everything, against real Chrome
make lint    # gofmt and go vet
make demo    # build, then run both demo forms
```

## Licence

MIT.
