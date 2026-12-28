# Adding someone to the cast

The cast lives in `internal/people/people.json`. An entry gives only the fields
that differ from the first person, and everything else is inherited from her.

```json
{
  "id": "one-letter",
  "who": "Soo-ah O, from Seoul",
  "assumption": "A family name has two letters or more",
  "fix": "Allow a single character.",
  "fields": {"given": "Soo-ah", "family": "O"}
}
```

Three rules keep the results meaningful.

**Change one thing.** If someone has both a long name and a foreign phone
number, a refusal does not say which was the problem. An address in another
country is one thing, because its parts only make sense together.

**Be ordinary somewhere.** Every name should be one that a clerk in the right
town would not look at twice. This is a list of people who are turned away, not
a list of strings that break parsers. Those exist already and are useful for
other reasons.

**Be invented.** Do not use the name of a person you know of.

`{n}` in an email address is replaced with something unique for each submission.
A country or region is written as `CODE|Name|Other name`: menus are matched on
any of them, and text boxes get the first full name.

Someone is only tried against a form that asks about what sets them apart. A
person with no postcode is not a fair test of a form that never asks which
country they live in.
