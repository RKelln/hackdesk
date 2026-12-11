// Placement engine for a check-in board. Pure functions, no I/O, no network.
// Runs in Node (tests, build) and is copied into the board page (see build_board.mjs).
//
// Data (all plain objects):
//   config  { teamMin, teamMax }
//   team    { id, label, brief, members: [personId], expected: number, merge: [teamId], together: bool }
//             together = they arrived as a team; any size is fine, so they are never flagged low or merged away
//             expected = people named by the team who are not on the roster (may or may not come)
//   arrived { [personId]: true }  plus  extra walk-ins live in `walkins`
//   walkin  { id, name, brief, role, team, gone }  gone = they left (unticked); they stay listed
// Rules (Ryan, 2026-12-09): a team that arrives together is never split; a team under teamMin
// present at the merge time joins another whole team. The engine only suggests; people decide.

export function present(team, arrived, walkins = []) {
  let n = 0;
  const ids = team.ids || [team.id];
  for (const id of team.members) if (arrived[id]) n++;
  for (const w of walkins) if (ids.includes(w.team) && !w.gone) n++; // gone: a walk-in who left
  return n;
}

// Teams as they stand after the merges people recorded ({from: into}). A merged team keeps every
// member of its parts (nobody is split), lists the parts in `ids`, and takes the parts' neighbours.
export function mergedView(teams, merged = {}) {
  const head = id => { const seen = new Set(); while (merged[id] && !seen.has(id)) { seen.add(id); id = merged[id]; } return id; };
  const out = new Map();
  for (const t of teams) {
    const h = head(t.id);
    const u = out.get(h) || { id: h, label: [], brief: [], members: [], expected: 0, merge: [], ids: [], together: true };
    u.together = u.together && !!t.together;
    u.label.push(t.label); if (t.brief) u.brief.push(t.brief);
    u.members.push(...t.members); u.expected += t.expected || 0;
    u.merge.push(...(t.merge || [])); u.ids.push(t.id);
    out.set(h, u);
  }
  return [...out.values()].map(u => ({ ...u, label: u.label.join(' + '), brief: [...new Set(u.brief)].join(' / '),
    merge: [...new Set(u.merge.map(head).filter(x => x !== u.id))] }));
}

export function status(team, arrived, config, walkins = []) {
  const p = present(team, arrived, walkins);
  return { id: team.id, present: p, listed: team.members.length, expected: team.expected || 0, low: !team.together && p < config.teamMin, full: p >= config.teamMax };
}

// Where a walk-in goes (Ryan, 2026-12-11). Returns every team that could take them, best first.
// A team with nobody here is not a team yet: it comes last (early in the day every team is like that).
// A team's size is who is here, plus, before the merge time, its listed people who have not arrived,
// since they may still come. Teams at teamMax are left out. Then, in order: a short team (one that came
// together included: staff ask them first), a team that stays at or under teamIdeal, one that stays at
// or under teamMax. Within each: teams that came together after the others, the walk-in's brief, a team
// with no one of the walk-in's role here, the team closest to the size being filled (so teams get
// finished), then plan order.
// opts: { role, roleOf: {personId: role}, beforeMerge, skip: [teamId], says: {teamId: 'yes'|'no'} }.
// says is what a team that came together told the desk: "no" leaves it out, "yes" treats it like any
// other team (no need to ask). A merged team takes "no" if any part said no.
// With config.walkinsToTogether false, a team that came together takes walk-ins only while short.
export function rankWalkin(brief, teams, arrived, config, walkins = [], opts = {}) {
  const ideal = config.teamIdeal || config.teamMax, toTogether = config.walkinsToTogether !== false;
  const skip = new Set(opts.skip || []), roleOf = opts.roleOf || {};
  const rows = [];
  const says = opts.says || {};
  teams.forEach((t, i) => {
    if (skip.has(t.id)) return;
    const ids = t.ids || [t.id];
    // Only a team that (still) came together as a whole has a say: once merged with others it has no button.
    const say = !t.together ? '' : ids.some(id => says[id] === 'no') ? 'no' : ids.some(id => says[id] === 'yes') ? 'yes' : '';
    if (say === 'no') return;
    const together = !!t.together && say !== 'yes';
    const here = present(t, arrived, walkins);
    const waiting = opts.beforeMerge ? t.members.filter(id => !arrived[id]).length : 0;
    const size = here + waiting;
    if (size >= config.teamMax) return;
    const short = here > 0 && size < config.teamMin;
    if (together && here > 0 && !short && !toTogether) return;
    const tier = here === 0 ? 3 : short ? 0 : size + 1 <= ideal ? 1 : 2;
    const match = brief && (t.brief || '').split(' / ').includes(brief);
    const hasRole = !opts.role || t.members.some(id => arrived[id] && roleOf[id] === opts.role) ||
      walkins.some(w => ids.includes(w.team) && !w.gone && w.role === opts.role);
    rows.push({ id: t.id, together, here, waiting, size, tier, match: !!match, needsRole: !hasRole,
      key: [tier, together ? 1 : 0, match ? 0 : 1, hasRole ? 1 : 0, here === 0 ? size : -size, i] });
  });
  rows.sort((a, b) => { for (let k = 0; k < a.key.length; k++) if (a.key[k] !== b.key[k]) return a.key[k] - b.key[k]; return 0; });
  // Before the merge time every team may be full of people still expected: then count only who is
  // here, and mark the rows, rather than leave the desk with nowhere to send someone.
  if (!rows.length && opts.beforeMerge) return rankWalkin(brief, teams, arrived, config, walkins, { ...opts, beforeMerge: false }).map(r => ({ ...r, overbooked: true }));
  return rows;
}

// The best team for a walk-in: { id, together }, or null when every team is full.
export function placeWalkin(brief, teams, arrived, config, walkins = [], opts = {}) {
  const r = rankWalkin(brief, teams, arrived, config, walkins, opts)[0];
  return r ? { id: r.id, together: r.together } : null;
}

// Seats left for walk-ins: teamMax less each team's size (with, before the merge time, the people
// still expected). A team that came together and said no to walk-ins has none.
export function seatsFree(teams, arrived, config, walkins = [], beforeMerge = false, says = {}) {
  return teams.reduce((n, t) => t.together && (t.ids || [t.id]).some(id => says[id] === 'no') ? n : n + Math.max(0, config.teamMax - present(t, arrived, walkins) -
    (beforeMerge ? t.members.filter(id => !arrived[id]).length : 0)), 0);
}

// Suggest whole-team merges so no team is under teamMin. Returns [{from, into, size}].
// Lowest team first; it joins the first neighbour in its list that is itself low (so two weak
// teams make one viable team), else the first neighbour that exists. Merged teams are never
// split and are not merged again in the same pass unless still low.
export function suggestMerges(teams, arrived, config, walkins = []) {
  const live = new Map(teams.map(t => [t.id, { id: t.id, merge: t.merge || [], size: present(t, arrived, walkins), parts: [t.id], together: !!t.together }]));
  const out = [];
  const resolve = id => { while (id && !live.has(id)) id = out.find(m => m.from === id)?.into; return id; };
  for (;;) {
    const lows = [...live.values()].filter(u => !u.together && u.size < config.teamMin).sort((a, b) => a.size - b.size);
    if (!lows.length || live.size < 2) break;
    const u = lows[0];
    const options = [...new Set(u.merge.map(resolve).filter(id => id && id !== u.id && live.has(id)))];
    const others = [...live.values()].filter(v => v.id !== u.id);
    let target = options.map(id => live.get(id)).find(v => !v.together && v.size < config.teamMin)
      || options.map(id => live.get(id)).find(v => v.size + u.size <= config.teamMax)
      || options.map(id => live.get(id))[0]
      || others.sort((a, b) => a.size - b.size)[0];
    if (!target) break;
    target.size += u.size;
    target.parts.push(...u.parts);
    live.delete(u.id);
    out.push({ from: u.id, into: target.id, size: target.size });
  }
  return out;
}

// Everyone on the roster who has not arrived, by team (for the "who are we missing" list).
export function missing(teams, arrived) {
  return teams.map(t => ({ id: t.id, ids: t.members.filter(id => !arrived[id]) })).filter(r => r.ids.length);
}
