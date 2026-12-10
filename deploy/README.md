# Deploying hackdesk

You need a machine with Docker and a name that points at it (a small VM from any provider is enough).

1. `hackdesk import`, `plan`, check and `move` on your own computer, to get `event.json`, `roster.json`
   and `teams.json`. Copy those three into `deploy/config/` on the machine. **They hold real names.**
2. `cp .env.example .env`; set `SITE_ADDRESS` (your name), `HACKDESK_STAFF_PASSPHRASE` (12+ characters), and
   optionally `ALLOWED_IPS`.
   The container runs as an unprivileged user and must be able to read the three files:
   `chmod 644 config/*`. Keep this folder on a machine only you use, and out of any synced or backed-up
   folder; `hackdesk import/plan` also leave `.bak` copies of earlier versions, delete those too.
3. `docker compose up -d`. Caddy gets the certificate by itself. Participants use the plain address
   (they type their name to see their team); staff sign in at `/staff`.
4. Give the passphrase to the desks by a different route than the link (spoken, or a card).
   Before the event, test `ALLOWED_IPS` from a device on the venue's wifi: with Docker and IPv6 a
   client can appear as the bridge address and be refused.
5. After the event: `docker compose down -v` deletes the check-in log, and delete `config/`.

Without Docker: build with `go build ./cmd/hackdesk` and run `hackdesk serve` behind any TLS proxy;
see `docs/SERVE.md`.

If it dies mid-event: restart it, the log is replayed. If it will not come back, build the offline board
(`hackdesk board --encrypt`) from the same three files and run the day from that.
