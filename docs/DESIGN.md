# hackdesk design

## Why

A community hackathon with mixed skills lives or dies in the first hour: people arrive, nobody knows
who is who, builders cluster, and the quiet people get left standing. Organisers who are librarians and
volunteers, not hackathon veterans, do this by hand from a form export, then half the people do not show
up and the plan breaks. hackdesk does the sorting and the no-show arithmetic so the humans can welcome
people.

## Principles

1. **Whole teams.** A team that arrived together is never split. When teams are short, whole teams merge.
   A big team beats a split one.
2. **Plain rules, explained.** Deterministic code, no model in the loop, every decision with a stated
   reason. A volunteer can overrule any of it; the tool only suggests.
3. **Minimum data.** Name, chosen theme, optional role, who they asked for. No email, no dietary,
   accessibility or other sensitive answers: the importer never reads columns it was not told to.
4. **Works offline, owned by the organiser.** One static binary; the day-of board is one HTML file.
   Nothing phones home. A hosted mode is optional and later.
5. **AI-optional.** An assistant can help tune settings and check results from ids alone
   (`plan` shows no names by default). Nothing requires one.
6. **Reusable.** Themes, team sizes, merge time and form columns are all in `event.json`.

## What exists

- `internal/model`: Person, Brief, Config, Team.
- `internal/importer`: CSV to roster. Named columns only, latest-registration-wins, teammate names matched
  to registrants (exact, or a registrant whose words are all in the typed name), both-ways links, notes for
  what could not be matched.
- `internal/engine/plan.go`: team formation (see README for the rules). Invariants tested on 600 random
  rosters: nobody lost or doubled; sizes within limits whenever a split exists; if none exists (for
  example 7 people with sizes 4 to 6) one bigger team is made.
- `internal/engine/checkin.go`: arrivals state (only ever added, so desks combine without clashes),
  merged views, whole-team merge suggestions, walk-in placement, existing-team headcounts.
- `internal/board`: the offline board (page and engine are embedded).
- `internal/engine/edit.go`: overrides, `Check`, `Move` (the assistant review loop).
- `internal/names`: forgiving name matching.
- `internal/server`: the shared event log, staff sign-in, `/api/me`.
- `cmd/hackdesk`: `import`, `plan`, `facts`, `check`, `move`, `board`, `signs`, `serve`, `wipe`.

## Roadmap

1. **Existing teams in the board** (venue-made teams with a headcount and no names). Engine support is in;
   the board page and `plan` do not use it yet.
2. **Generated merge neighbours with sizes in mind** (done by theme distance now).
3. **`hackdesk serve`** (built; see `docs/SERVE.md`; a TLS proxy and Docker setup are in `deploy/`): one small server on the organiser's laptop or box. Staff check people in from any
   device on the venue network; desks stay in sync live; a team-builder screen shows team sizes and merges;
   data in an append-only log with a delete command. Staff passphrase. Participants find their own team
   by typing their name (see decision 6). Needs the venue's agreement before
   a roster is held on a public server; on a local network it needs no one's.
4. **Agent export and apply**: `export --ids` gives a names-free view for an assistant; `apply` takes
   back a proposed plan and validates it (nobody lost, sizes, closed groups intact) before use.
5. **Cross-check the two engines**: the board page runs a JavaScript copy of the check-in rules. Either
   generate the page's engine from the Go one (WASM) or run both against shared fixtures in CI.
6. **A guide**: running a community AI hackathon, with the roles, the first hour, the no-show rule,
   printed lists, accessibility, and what to ask the venue before the day.
7. Releases (GoReleaser, as in the author's other Go tools), licence.

## Decisions

1. **Go, one static binary** (author's other tools are Go; volunteers cannot install runtimes).
2. **Planner, not optimiser.** A greedy planner with fixed tie-breaks is predictable and explainable; a
   volunteer can see why someone is where they are. Not a constraint solver.
3. **Open groups are fillers.** People who said they have teammates but are open to more are linked
   together but have no theme of their own, so they fill the smallest teams. Closed groups are their own
   team. (A solo marked closed is ignored: nobody is "closed" alone.)
4. **Under the minimum is the problem, over the maximum is not.** Merges and folds can exceed the
   maximum; nothing is ever made smaller than the minimum when a bigger team is possible.
5. **Names appear only on the person's own screen.** `plan` prints ids unless `--names`. Files that hold
   names are written with mode 0600.
6. **Self check-in was added on request** (it began as staff only). A typed name shows only that
   person's team; anything ambiguous goes to a volunteer; staff see who marked themselves and can untick
   them; the desk still serves people without a phone. `--no-self` turns it off.

## Moving one person (2026-12-09)

Conflicts on the day need more than whole-team merges. Staff can move one person or walk-in to another
team or a new one from the board. It is a `move` event in the log; `teams.json` is not rewritten. A
device names a new team (`x_` and a random string) so it works while offline; at most 30. New teams are
numbered after the planned ones. The planner still never splits a group; a person can, after a warning.

## Open questions

- Licence and repo home (author's call).
- How much of the check-in logic should live only in Go once the server exists.
- Whether "theme near" lists should be learned from a past event instead of hand-written.

## Same names (2026-12-09)

Decision: roster names are one person each; organisers make them different. The importer stops on
duplicates unless told `latest` (one person registered twice) or `separate` (different people). Walk-ins
are identified by a desk-chosen key, never by name, so same-name walk-ins are separate people everywhere.

## Review log (2026-12-09)

Two Sonnet reviews, a code review and a security review of the serve design and the board. Fixed from
them: board got zero sizes when `event.json` left them out; empty teams from unsplittable groups;
Go/JS drift (merging into small closed groups, exact brief matching, nil maps and merges in `Combine`);
accented names cut in half; delimiter ties and UTF-16; `move` deleting existing teams; files
overwritten silently and left world-readable; flags after ids in `move`; board content security
policy; paste and backup validation; merge cycle guard. Not fixed: Go and JS engines are still two copies, so fixtures should be shared (roadmap).
