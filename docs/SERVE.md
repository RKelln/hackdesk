# `hackdesk serve`

Several check-in desks, one shared answer. Each desk opens the same site in a browser, signs in with
one shared staff passphrase, and sees people ticked in on the other desks within a few seconds.

```
hackdesk serve --event event.json --roster roster.json --teams teams.json --data ./data \
  --listen 127.0.0.1:8080 --host checkin.example.org --expire 72h
```

Put a TLS proxy in front (Caddy is in `deploy/`). The cookie is `Secure`, so plain http works only with
`--dev` on the same machine. The staff passphrase comes from `HACKDESK_STAFF_PASSPHRASE`, from
`--passphrase-file`, or is made and shown once.

## Two pages

- **`/` is for participants.** They type their full name and see their own team ("Team 3", the theme),
  and they are marked as here. Teams can change during the day: they look again. No sign-in.
- **`/staff` is for the desks and team builders.** Shared passphrase, the board, walk-ins, merges. A
  person who checked in on their phone shows as "checked in on their phone" and the count says how many.
  Staff can untick them, so a friend checking someone in who is not here is undone in one click.
- `--no-self` (or `HACKDESK_SELF=0`) turns the participant page off; then `/` is the staff page.

### Name matching

Typing is forgiving: capitals, accents, spaces, hyphens, apostrophes, dots and word order do not matter
("Zoë O'Brien-Lee", "zoe obrien lee" and "Lee, Zoe" are the same). A middle name left out or added is
accepted: two or more different words must agree and the names may differ by one word. A first name typed
alone, a word repeated, or a string of guessed names finds nobody. If more than one person fits (two people called Ann Lee), or
nobody does, the page gives the same answer: "we cannot tell who that is; ask a volunteer". It never
guesses between people, and a walk-in who is not on the list is sent to the desk. A person listed as
"Ann Lee (2)" is found by typing that.

### What the participant page gives away

Only the typed person's own team label and theme, never another person's name. To limit guessing: the
site is limited to the venue's address at Caddy (`ALLOWED_IPS`), at most 30 lookups a second for the
whole server, a wait before every answer, one answer for "nobody" and "more than one", a 200-byte
limit on what is typed, and no search-as-you-type. Anyone on the venue wifi who knows a registered name
can see that person's team number. That is accepted (names only, no emails, and the team number is
printed on a table sign).

Two more things to know. Because everyone on the venue wifi reaches the server from one address, the
limit is global: one device sending lookups in a loop can make the page answer "busy" for everybody
until it stops. Staff sign-in is not affected, and the desk can still tick people in by hand. And
anyone who knows a name can mark that person as here from their phone: staff should treat "checked in
on their phone" as unverified until they see the person, and untick anyone who is not in the room.
`ALLOWED_IPS` is now required in `deploy/.env`, so the site is never open to the whole internet by
accident.

## How it works

- The page you get before signing in holds no roster. After sign-in it fetches the roster, teams and
  settings (`/api/board`), then every 3 seconds sends what this device changed and takes back the shared
  state (`/api/events`, `/api/state`).
- State is an append-only log in `--data` (`state.jsonl`, folder 0700, file 0600): arrive, unarrive,
  self-arrive, walk-in, move, merge, unmerge. A restart replays it. A tick that is already there is not an error and is
  not logged, so a desk cannot tell "already here" from "now here". Walk-ins carry a device-chosen
  key so a retry is not a second person; the server assigns their ids.
- Offline works: a device keeps its own list of changes not yet sent, shows "No connection", and sends
  them when the connection returns. If the server restarts (sessions are lost) or 12 hours pass, the
  sign-in appears over the board and the changes are sent after signing in. The device shows the
  server state plus its own unsent changes, so it never undoes another desk's ticks. An event that
  does not fit is skipped (and does not block the rest). Nothing is saved in the browser's storage in this mode; a reload signs in again
  and takes the state from the server.
- The paste/backup/start-over tools are hidden in this mode (start over would un-tick everyone for
  everyone).

## Security

| Threat | What is done |
|---|---|
| Names without signing in | The sign-in page carries no roster; every API route needs a session |
| Guessing the passphrase | At least 12 characters (or ~100 bits when made for you). The right passphrase is checked first and never waits or is refused; wrong ones wait 1 second and at most 10 a second get through for the whole server, so a flood cannot lock the desks out |
| Stolen cookie | `__Host-` prefix (Secure, Path=/, no Domain), HttpOnly, SameSite=Strict, in-memory sessions, 12 hours, sign-out ends it on the server |
| DNS rebinding, wrong host | Host header must be on the `--host` list (default: localhost) |
| Cross-site posts | POST needs an `Origin` equal to the Host, and JSON content type; bodies capped at 64 KB |
| Probing ids | Every bad event gets the same answer; "already here" looks like success |
| XSS | Names are text only; CSP with the script's hash, `connect-src 'self'`, no eval, no third parties |
| Bad or huge log | Replay skips junk, a cut last line and unknown ids; 1 MB line cap; 200,000 event cap; merge cycles refused |
| Data left behind | `--expire` (also on start), `hackdesk wipe` (refuses while a server runs on the folder), 0700/0600; the roster file and `.bak` copies are yours to delete |
| Insider with the passphrase | Accepted: they can see the roster. One shared passphrase means no revoking one person; change it between events |
| Network exposure | Caddy `remote_ip` can limit to the venue's address (`ALLOWED_IPS`); this is a second layer, not a replacement |

The server holds the roster (names) in memory and reads it from `roster.json` at start. It does not
write names to its log except walk-ins' names. Get the venue's written OK before holding a roster on a
public server; the encrypted offline board (`hackdesk board --encrypt`) is the fallback.

## Moving people on the day

Every person row (and walk-in) has a **Move** button. It opens a sheet listing the teams, each with how many
are here, plus **A new team**. The move is one more event on the shared log, so every desk shows it after its
next sync and `/` (the participant page) tells that person their new team. Notes:

- A made team is numbered on from the planned ones (Team 8 if the plan ran to 7). It has no printed table sign:
  print a spare with `hackdesk signs --spare N`, or write it on a sheet.
- Moving someone out of a group that came together warns you; it still works.
- A team that is emptied by moves shows "empty, table is free".
- In the offline (non-server) board a move is only on that device; the other desks are not told.
- A person can be moved back by moving them to their old team. Whole-team merges are still separate.
