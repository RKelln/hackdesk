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

## Read only what the job needs

| The organiser wants to | Read |
|---|---|
| import registrations, plan or change teams, make signs or a board, before the event | `references/setup.md` |
| fix or change something once check-in has started | `references/day-of.md` |
| set up, deploy, restart or secure the check-in server | `references/server.md` |
| delete the data after the event | `references/cleanup.md` |

If check-in may already have started, ask. Importing or planning again then attaches ticks to the wrong
people, so read `references/day-of.md` before changing any file.

## Rules the plan keeps

- A team that asked to stay together is never split. It can be any size.
- Short means fewer than `teamMin` **here** at the merge time. Short teams join a neighbour whole.
- Nobody is lost or doubled.

If the organiser asks for something against these, say what rule it breaks, then do what they decide.

To change hackdesk's code rather than run an event, follow `AGENTS.md` in the repo instead.
