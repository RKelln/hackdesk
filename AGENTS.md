# hackdesk: instructions for the working agent

To **run an event** with hackdesk (import, plan, board, server, day-of fixes), follow
`skills/hackdesk/SKILL.md`. It is a plain `SKILL.md` folder: any agent can read it, and a harness that
loads skills can be pointed at or linked to `skills/hackdesk/`.

To **change the code**, read `README.md`, then `docs/DESIGN.md`.

## Rules

- Keep this repo general. Do not name any one event, venue, organisation or server in code, docs or tests.
- Test with invented names only. Real rosters live outside this repo (`/events/` and `/private/` are ignored).
- Do not read a real roster unless the person asks for something that needs it. Work from ids
  (`hackdesk facts`, or `hackdesk plan` without `--names`).
- Plain language, near grade 6, in anything a volunteer or participant reads.
- The engine is pure: no I/O, no network, no randomness. Same input, same teams. Keep it that way.
- Never lose or double a person. Never split a team that asked to stay together (staff can, by hand,
  after a warning).
- Use `uv` for Python helper scripts, not bare pip.

## Checking a change

`go vet ./... && go test ./...`, then the browser checks in `tools/` (each says how to run it at the top).

## Map

| Path | What |
|---|---|
| `cmd/hackdesk/` | the command line |
| `internal/importer/`, `internal/names/` | reading exports; forgiving name matching |
| `internal/engine/` | planning, check, move, check-in rules |
| `internal/board/` | the board and participant pages; `engine.mjs` is the in-browser copy of the check-in rules |
| `internal/server/` | the shared event log, sign-in, `/api/me` |
| `deploy/`, `Dockerfile` | hosting |
| `tools/*_check.py` | browser checks (Playwright) |

## Things that bite

- The pages have a script-hash CSP: no inline handlers, no outside files.
- A new kind of server event needs: `apply` in `internal/server/state.go` (and replay), `applyEv` and
  `canon` in the board page, `/api/me` if it changes anyone's team, and a test for each.
- Check phone width (360px) for any change a person sees.
