# Data formats

hackdesk does not assume your form. You can (a) point `hackdesk import` at an export, or (b) write
`roster.json` yourself from any source and skip the importer. Everything is plain JSON.

## event.json

```json
{
  "title": "My hackathon",
  "teamMin": 3, "teamIdeal": 5, "teamMax": 6,
  "walkInReserve": 1,
  "mergeTime": "10:15",
  "briefs": [
    {"id": "priv", "label": "Privacy", "near": ["sec"], "aliases": ["Keeping data private"]},
    {"id": "sec", "label": "Security", "near": ["priv"]}
  ],
  "import": { "name": ["First name", "Last name"], "brief": "Theme", "role": "Role", "with": ["Friend 1", "Friend 2"] }
}
```

- `teamMin` (default 3): a team with fewer people **here** at the merge time is short and is suggested to
  join another whole team. A themes pool smaller than this folds into its nearest theme.
- `teamIdeal` (default 5): the size to aim for. `teamMax` (default 6): the largest planned team.
- `walkInReserve` (default 1): seats to keep free in each team when there is a choice, so people who turn
  up unregistered have somewhere to go. 0 fills teams to the maximum. It never pushes a team below `teamMin`.
- `briefs`: the themes or problem briefs people choose. `near` lists other brief ids, closest first, and
  says where a too-small theme folds and which teams are suggested for merging. `aliases` are other
  spellings found in the export. Leave `briefs` out and `import` makes them from the answers it finds.
- `import`: see below. Delete it if you write `roster.json` yourself.

## import (reading an export)

Input: delimited text (comma, tab, semicolon or pipe is found from the first line) or a JSON array of
objects. Excel: save as CSV first. A column is named by its header, the same in any case, or by
position: `"#3"`. `name` and `with` may be a list of columns (names are joined with a space).

| key | meaning |
|---|---|
| `name` | required |
| `brief` | the theme answer; matched to a brief's label, id or alias; for a multi-select ("A; B") the first match is used |
| `role` | optional; `roleDelimiter` (default `:`) keeps only the text before it; `noRole` lists answers that mean "none" (default: not sure, no preference, none, n/a) |
| `with` | free text naming people they want to be with; matched to registrants (same name, or a registrant whose words all appear in the typed name). Unmatched names are listed, never guessed |
| `closed` | `{"column": ..., "contains": ...}` or `"equals"`: they want to stay exactly as they are |
| `idPrefix` | default `p` |

Only the columns named here are read. People who appear twice (same name, any case) are merged; the
latest answers win.

## roster.json (write it yourself if you like)

```json
[
  {"id": "p1", "name": "Ann Fakelee", "brief": "priv", "role": "Builder", "with": ["p2"], "closed": false}
]
```

Only `id` and `name` are required; ids must be different. Keep it to what team building needs: no email,
no dietary or accessibility answers. `with` ids should be listed both ways (the importer does that).

## teams.json

```json
[
  {"id": "t1", "label": "Team 1", "brief": "Privacy / Security", "members": ["p1", "p2"],
   "together": false, "merge": ["t2", "t3"]}
]
```

`together: true` is a closed group (any size, never split or merged away). `merge` is the neighbour order.
Existing teams made outside hackdesk can be listed with `"existing": true` and a `"headcount"` instead of
members (supported by the engine; not yet by the board page).

## overrides.json (lasting changes before planning)

```json
{ "together": [["p3", "p4"]], "closed": ["p3"], "brief": {"p9": "access"}, "role": {"p9": "Builder"}, "apart": [["p5", "p6"]] }
```

`hackdesk plan --overrides overrides.json`. Unknown ids are errors. For a small last change to a finished
plan use `hackdesk move` instead.

## Working with an assistant

`hackdesk facts` prints the settings and the roster **without names**. `hackdesk plan` prints ids unless
you pass `--names`. An assistant can read those, propose `overrides.json` or `move` commands, and run
`hackdesk check` to confirm nobody was lost or doubled. It never needs the names.
