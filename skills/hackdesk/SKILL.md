---
name: hackdesk
description: Run team formation and check-in for a community hackathon with the hackdesk tool. Use when asked to import a registration export, plan or change teams, move people between teams, build the check-in board or table signs, run or deploy the check-in server, fix something on the day of the event, or clean up the data afterwards.
---

# Working with hackdesk

hackdesk imports a registration export, plans teams by fixed rules, and runs check-in. You help the
organiser; the organiser decides. Run `hackdesk help` for the commands. Build with
`CGO_ENABLED=0 go build -o hackdesk ./cmd/hackdesk` if there is no binary.

## Names are private

`roster.json`, `teams.json`, `board.html`, form exports and the server's data folder are about real
people. What you read may be sent to the company that runs your model.

- Work from ids. `hackdesk facts` prints the roster without names; `hackdesk plan` prints ids only.
- Do not open a file that holds names unless the organiser asks for something that needs it (fixing a
  spelling, finding one person). Say that you are about to read it, and read as little as you can.
- Never put real names in git, a web service, a ticket, a memory file or a test.

## Files

All in one private folder per event, outside any repo:

| File | What it is |
|---|---|
| `event.json` | team sizes, merge time, themes, which export columns to read |
| `roster.json` | people (made by `import`, or written by hand) |
| `teams.json` | the plan (made by `plan`, changed by `move`) |

Formats are in `docs/FORMATS.md`. Re-running a command keeps the previous file as `.bak`.

## Before the event

1. Write `event.json`. Defaults: `teamMin` 3, `teamIdeal` 5, `teamMax` 6.
2. `hackdesk import --form export.csv`. Report every note it prints (unmatched teammates, repeat
   registrations, unknown themes). Do not guess who a typed name means; ask.
3. `hackdesk plan`. Read the notes.
4. Review with `hackdesk facts`. For lasting changes write `overrides.json` and plan again
   (`--overrides`). For a small change to a finished plan use `hackdesk move --to <team> <ids>`
   (or `--new "Team 9"`).
5. `hackdesk check` after every change. No errors before you hand anything over.
6. `hackdesk signs --spare 2` (table sheets, no names) and either `hackdesk board --encrypt`
   (one file, one desk) or `hackdesk serve` (several desks; `docs/SERVE.md`).

## Rules the plan keeps

- A team that asked to stay together is never split. It can be any size.
- Short means fewer than `teamMin` **here** at the merge time. Short teams join a neighbour whole.
- Nobody is lost or doubled.

If the organiser asks for something against these, say what rule it breaks, then do what they decide.

## On the day

Staff do check-ins, walk-ins, merges and single-person moves **on the board** (`/staff`). Point them
there first. Changes made on the board live in the server's log, not in `teams.json`.

**After check-in has started:**

- **Do not import again or plan again.** Person ids follow the order of rows in the export, and team
  ids follow the plan. New ids would attach ticks and moves to the wrong people.
- A late or missing person: add them as a walk-in on the board.
- A misspelled name: edit that `name` in `roster.json`, change nothing else, run `hackdesk check`,
  restart the server. The log is replayed, so ticks are kept. Staff sign in again.
- Do not `hackdesk wipe` and do not delete the data folder.
- If the server will not come back, `hackdesk board --encrypt` from the same files is the fallback.
  It starts with no ticks.

## Running the server

Setup is in `deploy/README.md` (Docker, or a service behind a web server you already have).

- Real names on a hosted server need the venue's written OK. Test with invented names first.
- Ask before changing a server, and say what you will change. Back up the web server's config and
  validate it before reloading: other sites may share it.
- Keep the passphrase out of the command line, the repo and your replies. Hand it over by another
  route than the link.
- **Expiry:** `--expire` counts from the first start of the log. Test data left over from days
  earlier can make the server wipe and stop during the event. Stop the server and `hackdesk wipe`
  before real check-in begins.

## Afterwards

Stop the server, `hackdesk wipe --data <folder>`, then delete the roster, teams, board files, exports
and `.bak` copies, here and on the server. Confirm with the organiser before deleting.

## Checking changes to hackdesk itself

`go vet ./... && go test ./...`, then the browser checks in `tools/` (each says how to run it at the
top). Use invented names. `AGENTS.md` has the rules for the code.
