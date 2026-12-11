# Running a community AI hackathon with hackdesk

The order of work, with what each step is for.

1. **Collect registrations** in any form. Ask for a name, a theme choice, an optional role, and (free
   text) who they want to be with. Ask nothing else you do not need: no email in the export you give hackdesk.
2. **Describe your event** in `event.json`: team sizes (defaults 3 / 5 / 6), how many seats to keep open
   for walk-ins, the themes ("briefs") and which ones are near each other.
3. **Import** (`hackdesk import`): read the export. Check the notes it prints: unmatched teammates,
   duplicate registrations, unknown themes.
4. **Plan** (`hackdesk plan`). Groups who asked to stay together are never split. Read the notes.
5. **Review.** `hackdesk facts` prints the roster without names; an assistant can propose
   `overrides.json` or `move` commands from that, and `hackdesk check` confirms nobody was lost or
   doubled. You decide.
6. **Tell people their team** however you already do (your site, email).
7. **Check-in day.** Wipe any test data first (`hackdesk wipe`). Run `hackdesk serve` (several desks) or hand out the encrypted board (one desk).
   At the merge time press "Who should merge?": short teams are suggested to join a neighbour whole.
   "Find someone" matches any part of a name and lists everyone who fits, so staff pick; if nothing
   fits, it lists people who share a whole word with what was typed ("Cy Smith" finds someone listed as
   "Cy"). The walk-in step offers the same people before it adds anyone, so nobody is added twice.
   Walk-ins get the team with room and the right theme. If one person needs to change teams, press
   **Move** beside their name.
   Do not import or plan again once check-in has started: ids would change.
8. **After.** `hackdesk wipe`, delete the roster and exports.

What you give up by using it: it plans by rules you can read (`docs/DESIGN.md`), not by judgement of
people. Look at the plan before you send it.

## Self-service

With `hackdesk serve`, tell people the site address. On their phone they type their name and see their
team number, and they are marked as arrived. If teams change, tell them to look again. Staff keep the
desk for people who are not on the list, who get a team from the board's walk-in step. Names are matched
forgivingly (accents, punctuation and word order do not matter); if two people share a name, the page
sends them to a volunteer.

## Team numbers and tables

Every team gets a number, including groups who arrived together. Print the table signs
(`hackdesk signs --spare 2`: one big number and the theme per sheet, no names) and put one on each
table. `--two-up` puts two signs on each landscape page to cut down the middle (half the paper); `--no-theme`
leaves the theme off, for a day when teams may merge or change topic. The check-in board shows a large "Team N" after each check-in and walk-in, so the desk says one
thing: "you're Team 3, table 3". If short teams are merged on the day, people are sent to the team they
merged into.
