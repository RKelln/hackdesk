# hackdesk

Software for people who run a community hackathon: read the registration form, form teams, run check-in,
and handle the people who do not show up. It is made for events where most people are beginners, many
are not confident with computers, and the room is a public library or community centre.

**Status:** v0.0.x, early. Import, team planning and an offline check-in board work and are tested on
invented data. A live multi-desk check-in server, venue-made teams and an AI-agent export are planned
(see `docs/DESIGN.md`). It was first used for a library hackathon.

## What it does

```sh
hackdesk import --form export.csv     # form export -> roster.json (reads only the columns you name)
hackdesk plan                         # roster.json -> teams.json, with notes on what it did
hackdesk facts                        # the roster without names, for an assistant to read
hackdesk check                        # nobody lost or doubled; sizes; seats free for walk-ins
hackdesk move --to t2 p5 p7           # a small change to a finished plan
hackdesk board [--encrypt]            # teams -> board.html: an offline check-in board; --encrypt locks the names
hackdesk serve                        # the same board for several desks, in sync (docs/SERVE.md, deploy/)
```

Team sizes are settings: `teamMin` (default 3), `teamIdeal` (5), `teamMax` (6), and `walkInReserve`
(default 1: leave a seat free in each team where there is a choice, so unregistered people have a place).
Input is not assumed: CSV, TSV, semicolon or pipe files, or a JSON array; columns by header (any case) or
position; names across several columns; theme aliases. Or write `roster.json` yourself. See
`docs/FORMATS.md`.

- **Import** reads only the columns `event.json` names. Emails, phone numbers, dietary and
  accessibility answers are never read. People who registered twice are merged (latest answers win).
  Names typed in "who do you want to be with" are matched to registrants; the ones it cannot match are
  listed for a person to fix.
- **Plan** is plain rules, no AI and no randomness: the same roster gives the same teams.
  People who asked to be together stay together. A group that wants to stay as it is becomes its own
  team at any size. People with the same theme fill teams of about the target size. A theme too small
  for a team folds, whole, into the nearest theme. Roles are spread where they can be (roles are
  optional). Nobody is lost or doubled, and every choice is explained in the notes.
- **Board** is one HTML file for the volunteers on the day: tick people off, see which teams are short,
  get whole-team merge suggestions at the merge time (nobody is split), place walk-ins, combine several
  desks by copy and paste, print the lists. It works with no network.

## Privacy

`roster.json` and `board.html` hold real names. Keep them in a private folder and out of git. hackdesk
makes no network requests. `hackdesk plan` shows ids, not names, unless you pass `--names`, so its output
is safe to give to an AI assistant that is helping you tune the settings.

## Build and test

```sh
make test
make build        # ./hackdesk, one static binary
```

`testdata/` has an invented form and settings to try it on.

## Licence

To be decided by the author.
