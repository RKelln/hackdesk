# Setting up an event

## Files

All in one private folder per event, outside any repo:

| File | What it is |
|---|---|
| `event.json` | team sizes, merge time, themes, which export columns to read |
| `roster.json` | people (made by `import`, or written by hand) |
| `teams.json` | the plan (made by `plan`, changed by `move`) |

Formats are in `docs/FORMATS.md` at the root of the hackdesk repo; read it when writing or fixing these files. Re-running a command keeps the previous file as `.bak`.

## Steps

1. Write `event.json`. Defaults: `teamMin` 3, `teamIdeal` 5, `teamMax` 6.
2. `hackdesk import --form export.csv`. Report every note it prints (unmatched teammates, repeat
   registrations, unknown themes). Do not guess who a typed name means; ask.
3. `hackdesk plan`. Read the notes.
4. Review with `hackdesk facts`. For lasting changes write `overrides.json` and plan again
   (`--overrides`). For a small change to a finished plan use `hackdesk move --to <team> <ids>`
   (or `--new "Team 9"`).
5. `hackdesk check` after every change. No errors before you hand anything over.
6. `hackdesk signs --spare 2` (table sheets, no names; `--two-up` for two per page, `--no-theme` for numbers only) and either `hackdesk board --encrypt`
   (one file, one desk) or `hackdesk serve` (several desks; `docs/SERVE.md`).
