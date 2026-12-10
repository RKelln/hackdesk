# Running the check-in server

Setup steps are in `deploy/README.md` at the root of the hackdesk repo (Docker, or a service behind a web server you already have).

- Real names on a hosted server need the venue's written OK. Test with invented names first.
- Ask before changing a server, and say what you will change. Back up the web server's config and
  validate it before reloading: other sites may share it.
- Keep the passphrase out of the command line, the repo and your replies. Hand it over by another
  route than the link.
- **Expiry:** `--expire` counts from the first start of the log. Test data left over from days
  earlier can make the server wipe and stop during the event. Stop the server and `hackdesk wipe`
  before real check-in begins.
