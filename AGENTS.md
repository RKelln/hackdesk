# hackdesk: instructions for the working agent

Read `README.md`, then `docs/DESIGN.md`.

- Keep this repo general. Do not name any one event, venue or organisation in code, docs or tests.
- Test with invented names only. Real rosters live outside this repo (`/events/` and `/private/` are ignored).
- Plain language, near grade 6, in anything a volunteer reads.
- The engine is pure: no I/O, no network, no randomness. Same input, same teams. Keep it that way.
- Never lose or double a person. Never split a team that asked to stay together.
- Do not read a real roster. Work from ids (`hackdesk plan` without `--names`), or ask the person.
- Use `uv` for Python helper scripts, not bare pip.
