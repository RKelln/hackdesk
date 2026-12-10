# On the day of the event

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
