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
- `walkinsToTogether` (default true): whether the board may suggest a walk-in for a team that came
  together once it has `teamMin` here. The board then tells staff to ask the team first. False: such a
  team takes walk-ins only while it is short.

Where the board suggests a walk-in goes: never a team with nobody here, unless no team has anyone yet.
A team's size is who is here plus, before `mergeTime` (by the desk's clock, and until a merge is
recorded), its registered people who have not arrived: they keep their seats. If that leaves every team
full, the board counts only who is here and says so. Then: first a short team (one that came together
included), then a team that stays at or under `teamIdeal`, then one that stays at or under `teamMax`.
Within each step, teams that came together come after the others, then teams of the walk-in's brief,
then teams with nobody of the walk-in's role here (if the desk gave one), then the team closest to that
size. The desk sees the best three with the reason for each. For a team that came together it can press
"They said no". That is shared with every desk, like the "Walk-ins: ask / yes / no" button on each
preformed team: "no" means the team is never suggested, "yes" means it is treated like any other team
(no need to ask). Staff can always pick a
team themselves; "Find someone" also finds walk-ins, and "Walk-in joins them" puts a new walk-in on a
friend's team.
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
| `duplicates` | what to do when two rows have the same name. `"error"` (default) stops and lists them, so nobody is merged or lost by a guess. `"latest"`: it is one person who registered twice, the latest answers win. `"separate"`: they are different people, told apart as "Ann Lee (2)", or by the `disambiguate` column in brackets |
| `disambiguate` | a column that tells same-named people apart (a neighbourhood, a school). Never an email address |
| `idPrefix` | default `p` |

Only the columns named here are read. A name must be one person, so the importer never merges two rows
on its own: see `duplicates`. The simplest fix is in your export: add a number or a detail to the second
person's name. A teammate typed with a name that two people share is not guessed; the importer lists it
for you to set by hand. In `roster.json`, ids are what matter: names may repeat, but make them different
enough that a desk can tell the people apart.

Names are matched forgivingly everywhere (teammates typed on the form, and people finding their own
team): capitals, accents, spaces, hyphens, apostrophes, dots and word order are ignored, and a middle
name may be missing or added. Two people who fit one typed name are never guessed between.

Walk-ins (people not on the roster) are always new people, even with the same name as someone registered
or as another walk-in. The check-in board offers a registered person with the same name first ("that is
them: check in") so nobody is counted twice by accident.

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
