# `hackdesk serve`: design and threat model (shelved)

Status: design, revised after a security review. Nothing here exists in code. The offline board
already works with no server and makes no network request (a content security policy now enforces
that in the browser). Build `serve` only if several desks need live counts, and only with the
organiser's and the venue's agreement. It is fine never to build it.

## What changed after review

The first draft had a server holding the roster, two passcodes, SSE, built-in TLS and expiry timers.
The review's main point: **keep names off the server.** The board file on each device already holds
the roster. The server then only relays ids and counts, which removes most of the risk.

## v1: a dumb relay for the existing desk format

- One Go binary, standard library only. `hackdesk serve --event event.json --teams teams.json`.
  It reads **team ids and person ids only** (no names) so it can validate what it relays.
- It stores a log of events: `arrive(id)`, `unarrive(id)`, `walkin(team, server-assigned id)`,
  `merge(from, into)`. No walk-in names: a name is typed on the device and stays there; the server
  stores the walk-in's number and team.
- Server-sequenced, last write wins per id, idempotency keys for retries. Un-arrive exists, because
  the commonest mistake is checking in the wrong person with the same name.
- Clients poll every 3 seconds (10 devices). No SSE.
- One staff passcode, five random words, printed once to the organiser's terminal, not stored. Each
  attempt costs a flat 1 second. A valid session is never blocked, and there is no global lockout (it
  would let anyone with the URL lock volunteers out; per-address limits are useless behind a hotspot).
- Session cookie: `__Host-` prefix (so `Secure`, `Path=/`, no `Domain`), `HttpOnly`, `SameSite=Strict`,
  in memory only. "Lock this device" ends the session on the server.
- Every request needs a valid `Host` (allowlist, against DNS rebinding) and every POST an `Origin`
  that matches (a missing `Origin` is refused). JSON only, strict decoding, 64 KB bodies.
- Errors are the same for "unknown id" and "already here", so ids cannot be enumerated.
- Headers: CSP with the page script's SHA-256 (static, computed at build time, works for the file and
  the served page), `nosniff`, `no-referrer`, `no-store`. No CORS. No third-party requests.
- The login page is separate and holds no roster. Data reaches a device only by the API.
- Log replay: ignore a truncated last line, cap line and file size, ignore unknown ids, a version
  header, a lock on the data directory so two instances cannot run. Merge chains are cycle-guarded.
- `hackdesk wipe` deletes the data directory. Expiry on start: wipe if the log is older than the
  limit. Deleting is best effort on SSD and APFS; keep `data/` on an encrypted volume, and out of
  synced folders (Syncthing, Dropbox, Time Machine).

## Transport

- Default listen: loopback. Another address needs `--listen`. There is no "I know this is plain
  HTTP" switch, because everyone would use it.
- Plain HTTP on a hotspot the organiser owns is defensible **because the server holds ids and counts
  only**. Library wifi probably isolates clients and an open port there may trip IT alarms: use the
  organiser's hotspot, or a hosted server behind a TLS proxy. Ask the venue's IT first.
- No built-in TLS or ACME in v1.

## Cut from v1

Team-builder role and a second passcode, SSE, exponential backoff, a daemon expiry timer, an
offline-first sync layer (the board is already offline), names on the server.

## Threats

| Threat | Mitigation |
|---|---|
| Sniffing on venue wifi | ids and counts only; own hotspot or TLS proxy |
| Guessing the passcode | 55 bits, 1 s per try, never blocks a valid session |
| DNS rebinding, cross-origin posts | `Host` allowlist, `Origin` required, `__Host-` cookie |
| CSRF | `SameSite=Strict`, `Origin`, JSON-only |
| XSS | text-only rendering, CSP script hash, names never reach the server |
| Roster export by a session | the server has no names to export; counts leak little |
| Id enumeration | identical errors |
| Tampered or truncated log | tolerant replay, size caps, version header |
| Lost or shared device | session ends on lock; the board file holds the roster (see below) |
| Passcode on a screen share or shared note | one secret, rotated per event; accept the insider case and say so |
| Data left behind | `wipe`, expiry on start, encrypted volume |

## The board file and its roster

The board holds every name. If the file is emailed, AirDropped or left in Downloads, the permission
bits are gone. Already done: written 0600 through a temp file and rename (the mode is set even when the
file existed), the old version kept as `.bak` at the same mode, a CSP with `connect-src 'none'`, a
"clear every tick and walk-in name on this device" button that also removes the saved copy, validation
of pasted desk strings and backup files, a cycle guard on merges.

Done: `hackdesk board --encrypt` (AES-256-GCM, key from a passphrase by PBKDF2, decrypted in memory by the
page), so a lost or forwarded file shows nothing. The passphrase is made and shown once, or read from
`--passphrase-file`. Opening needs a browser with WebCrypto (Chrome; file:// works there; Safari on a
file may not, so test the library MacBooks, or serve the file over https).

Still to do: expiry timestamp on the saved state; a "shred the
printout" line on the print view.

## Open questions

1. Is a hotspot realistic for TPL, or does it have to be a hosted server (needs TPL's written OK)?
2. Do volunteers use their own phones? If so the saved-state-on-device risk is bigger.
3. Does anyone want live counts enough to justify any of this over copy/paste between desks?
