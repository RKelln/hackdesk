# `hackdesk serve`: design and threat model (not built yet)

Status: design for review. Nothing in this file exists in code. The offline board needs no server and
makes no network request; `serve` is for events with several check-in desks that want live counts.

## Goal and non-goals

Goal: staff at several devices check people in; counts and team sizes stay in sync; the team builders
see short teams and suggested merges live; it keeps working when wifi drops.

Non-goals (v1): participant self check-in or self lookup; accounts; email or SMS; analytics; any request
to another server; storing anything after the event.

## Shape

- One static Go binary, standard library only. `hackdesk serve --event event.json --roster roster.json
  --teams teams.json --data ./data --listen 127.0.0.1:8443`.
- The roster is read from the file at start and held in memory; it is never written back out.
- Mutable state is an append-only log of arrivals, walk-ins, recorded merges (one JSON object per line,
  `data/state.jsonl`, directory 0700, files 0600, fsync on write). Arrivals only add; a replay rebuilds
  the state; two desks cannot conflict.
- The UI is the existing board page plus a sync layer: it keeps working from local state if the server is
  unreachable and sends its additions when it can (offline-first), so a wifi dropout does not stop check-in.
- API: `POST /api/login`, `GET /api/state` (poll or SSE), `POST /api/arrive`, `POST /api/walkin`,
  `POST /api/merge`, `POST /api/lock`. JSON only, strict decoding, 64 KB body limit.

## Who may do what

- **Staff passcode**: arrive, walk-in, view state. **Team-builder passcode**: also record merges and
  undo them. Both are generated at start (five random words from a built-in list, about 55 bits), printed
  on the organiser's terminal once, never stored in a file or log.
- A session cookie after login: random 128-bit id, `HttpOnly`, `SameSite=Strict`, `Secure` when TLS,
  server-side expiry (12 h, 30 min idle on the team-builder role), a visible "lock this device" button.
- Login: constant-time compare, per-address and global rate limits, exponential backoff, a lockout
  message that tells staff to ask the organiser.
- No participant-facing routes. Every route except the login page and static assets needs a session.

## Transport

- The server refuses to listen on anything but loopback unless `--listen` is given, and refuses a
  non-loopback address without TLS unless `--i-know-this-is-plain-http` is also given.
- TLS: `--tls-cert/--tls-key`, or behind a reverse proxy that terminates TLS (the usual hosted setup).
  Venue wifi is shared and hostile by assumption: names and the passcode must not cross it in the clear.
  Open question: a good no-warning TLS story for a laptop on a venue LAN (mkcert-style local CA on staff
  devices, or a hosted server, or a hotspot owned by the organiser).
- Headers: `Content-Security-Policy: default-src 'self'; script-src 'self' 'nonce-...'; base-uri 'none';
  frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`,
  `Cache-Control: no-store`. No CORS. No third-party requests at all.

## Data handling

- The API returns names only to a logged-in session, and only name, brief, role and team: no `with`
  links, no emails (never read in the first place).
- Logs hold person ids and counts, never names, passcodes or cookies. Access logs are off by default.
- Walk-in names are length-limited (80), control characters removed, and always rendered as text
  (`textContent`), never as HTML.
- `--expire 48h`: at that time the state log is overwritten and removed and the process exits.
  `hackdesk wipe` does the same by hand. The roster file is the organiser's to delete.
- The binary makes no outbound connections; a test asserts the packages it links.

## Threats considered

| Threat | Mitigation |
|---|---|
| Sniffing names or the passcode on venue wifi | TLS required off loopback; passcode never in a URL |
| Guessing the passcode | 55-bit passcode, rate limits, backoff |
| Stolen or unlocked tablet | idle expiry, lock button, short sessions; no data kept on the device beyond the page's own state |
| CSRF | `SameSite=Strict`, `Origin` check on every POST, JSON content type required |
| XSS via walk-in names or brief labels | text-only rendering, CSP with nonces, no inline handlers |
| Roster over-exposure | only fields needed, only to sessions; no bulk export route |
| Abuse by an attendee with the URL | no route works without a session |
| Malformed or huge requests | strict JSON, size limits, per-session rate limits |
| Data left behind after the event | expiry, wipe command, 0600/0700 permissions |
| Dependency compromise | standard library only |
| Two desks disagree | additions only; replay of the log gives one answer |
| Server dies mid-event | the offline board and printed lists are the fallback; clients keep local state |

## Open questions for the reviewer

1. Is 55 bits of passcode with the stated rate limits enough for a volunteer-typed secret at an event?
2. Is `SameSite=Strict` plus an `Origin` check enough CSRF protection here?
3. What is the least bad TLS story for a LAN-only run by a non-expert?
4. Is anything in the API an oracle for the roster (timing, errors, counts) that I have missed?
5. Is replaying an append-only log from disk safe against a tampered file?
