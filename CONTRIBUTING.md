# Contributing

New people for the cast, countries, field wording and bug reports are all
welcome.

```bash
git clone https://github.com/navingamage/mononym && cd mononym
make test    # needs Chrome, Chromium, Edge or Brave
make demo
mononym demo --serve    # leaves both demo forms running to poke at
```

There are no dependencies beyond Go's standard library, and it should stay that
way.

## Where things are

| | |
|---|---|
| `internal/people` | the cast, and the countries they can start from |
| `internal/form/detect.js` | works out what each input is asking for |
| `internal/form` | fills in the form and judges what happened |
| `internal/chrome` | drives the browser over a pipe |
| `internal/demo` | two built-in forms, one strict and one kind |
| `internal/report` | text, HTML and GitHub output |

## Adding someone

Read [docs/people.md](docs/people.md) first. Then add them to
`internal/people/people.json`, and to the expected results in
`internal/form/form_test.go`. The kind demo form has to let everybody in, since
a tool that asks for the impossible is no use.

## A field it guesses wrong

Send the smallest form that shows it, as HTML, and what
`mononym fields` printed. Wording lives in `RULES` at the top of
`internal/form/detect.js`.
