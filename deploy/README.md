# Deploying hackdesk

Two ways: Docker (below), or, on a server that already runs a web server, as a plain service.

## With Docker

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


If it dies mid-event: restart it, the log is replayed. If it will not come back, build the offline board
(`hackdesk board --encrypt`) from the same three files and run the day from that.

## Without Docker, beside a Caddy you already run

hackdesk is one static program. These steps assume Linux with systemd; change the names and port to suit.

1. Build for the server: `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o hackdesk ./cmd/hackdesk`,
   and copy it to `/usr/local/bin/`.
2. Make a user with no login: `sudo useradd --system --no-create-home --shell /usr/sbin/nologin hackdesk`.
3. Put `event.json`, `roster.json`, `teams.json` in `/etc/hackdesk/` (owner `root`, group `hackdesk`,
   folder 0750, files 0640). Put `HACKDESK_STAFF_PASSPHRASE=...` in `/etc/hackdesk/env` (0600, root).
4. `/etc/systemd/system/hackdesk.service`:

   ```ini
   [Unit]
   Description=hackdesk check-in
   After=network-online.target

   [Service]
   User=hackdesk
   EnvironmentFile=/etc/hackdesk/env
   StateDirectory=hackdesk
   StateDirectoryMode=0700
   WorkingDirectory=/etc/hackdesk
   ExecStart=/usr/local/bin/hackdesk serve --data /var/lib/hackdesk/data --listen 127.0.0.1:8080 --host checkin.example.org
   Restart=on-failure
   NoNewPrivileges=yes
   ProtectSystem=strict
   ProtectHome=yes
   PrivateTmp=yes

   [Install]
   WantedBy=multi-user.target
   ```

   Check that the port is free first. Then `sudo systemctl daemon-reload && sudo systemctl enable --now hackdesk`.
5. Back up the Caddyfile, then add a site:

   ```
   checkin.example.org {
       # optional: only the venue's public address may reach it
       # @outside not remote_ip 203.0.113.7
       # respond @outside "Not available from here." 403
       encode zstd gzip
       reverse_proxy 127.0.0.1:8080
   }
   ```

   Validate as the user Caddy runs as (`sudo -u caddy caddy validate --config /etc/caddy/Caddyfile`;
   validating as root can leave log files the service cannot write), then `sudo systemctl reload caddy`.
6. Test with invented names from a phone on mobile data. Before real check-in: stop the service,
   delete the test log (`sudo hackdesk wipe --data /var/lib/hackdesk/data`), put the real files in
   place, start it again.
7. Afterwards: stop and disable the service, wipe the data, delete `/etc/hackdesk/`, remove the site.
