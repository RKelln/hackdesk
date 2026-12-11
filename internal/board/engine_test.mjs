// Tests for engine.mjs: `node --test internal/board/engine_test.mjs` (make test-js). The same cases as
// TestWalkinRules and TestWalkinWaitsForListedPeopleRolesAndNo in internal/engine, so the board and the
// Go mirror agree.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { placeWalkin, rankWalkin, mergedView, seatsFree } from './engine.mjs';

const cfg = { teamMin: 4, teamIdeal: 5, teamMax: 6 };
const here = (...ids) => Object.fromEntries(ids.map(i => [i, true]));

test('walk-ins: never an empty team, short first, then to ideal, together teams ask', () => {
  const ts = mergedView([
    { id: 't1', brief: 'Privacy', members: ['a1', 'a2', 'a3', 'a4', 'a5'] },
    { id: 't2', brief: 'Access', members: ['b1', 'b2', 'b3', 'b4'] },
    { id: 't3', brief: 'Privacy', members: ['c1', 'c2', 'c3', 'c4'], together: true },
    { id: 't4', brief: 'Access', members: ['d1'], together: true }]);
  const st = here('a1', 'a2', 'a3', 'a4', 'a5', 'b1', 'b2', 'b3', 'b4', 'c1', 'c2', 'c3', 'c4');
  const w = [{ id: 'w1', team: 't2' }];
  assert.equal(placeWalkin('', ts, {}, cfg, [], { beforeMerge: true }).id, 't2');
  assert.equal(placeWalkin('Privacy', ts, st, cfg).id, 't2');
  assert.deepEqual(placeWalkin('', ts, st, cfg, w), { id: 't3', together: true });
  assert.equal(placeWalkin('', ts, st, { ...cfg, walkinsToTogether: false }, w).id, 't1');
  assert.equal(placeWalkin('', ts, st, cfg, w, { says: { t3: 'no' } }).id, 't1');
  // merged with a team that did not come together: the old no no longer applies (no button to undo it)
  const merged = mergedView([{ id: 't1', members: ['a1'] }, { id: 't3', members: ['c1', 'c2', 'c3', 'c4'], together: true }], { t1: 't3' });
  assert.equal(placeWalkin('', merged, here('a1', 'c1', 'c2', 'c3', 'c4'), cfg, [], { says: { t3: 'no' } }).id, 't3');
  assert.equal(seatsFree(ts, st, cfg, w, false, { t3: 'no' }), seatsFree(ts, st, cfg, w) - 2);
  assert.deepEqual(placeWalkin('', ts, st, { ...cfg, walkinsToTogether: false }, w, { says: { t3: 'yes' } }), { id: 't3', together: false });
  const short = here('a1', 'a2', 'a3', 'a4', 'a5', 'b1', 'b2', 'b3', 'b4', 'c1', 'c2', 'c3');
  assert.equal(placeWalkin('Access', ts, short, { ...cfg, walkinsToTogether: false }).id, 't3');
});

test('walk-ins: people still expected, roles, teams that said no, fallback', () => {
  const v = mergedView([
    { id: 't1', brief: 'Privacy', members: ['a1', 'a2', 'a3', 'a4', 'a5'] },
    { id: 't2', brief: 'Privacy', members: ['b1', 'b2', 'b3', 'b4'] },
    { id: 't3', brief: 'Privacy', members: ['c1', 'c2', 'c3', 'c4'] }]);
  const st = here('a1', 'a2', 'a3', 'a4', 'b1', 'b2', 'b3', 'b4', 'c1', 'c2', 'c3', 'c4');
  assert.equal(placeWalkin('', v, st, cfg).id, 't1');
  assert.equal(placeWalkin('', v, st, cfg, [], { beforeMerge: true }).id, 't2');
  assert.equal(placeWalkin('', v, st, cfg, [], { role: 'Designer', roleOf: { a1: 'Designer', b1: 'Designer' } }).id, 't3');
  const ws = [{ id: 'w', team: 't2', role: 'Designer' }, { id: 'x', team: 't1' }, { id: 'y', team: 't3' }];
  assert.equal(placeWalkin('', v, st, cfg, ws, { role: 'Designer', roleOf: { a1: 'Designer' } }).id, 't3');
  assert.equal(placeWalkin('', v, st, cfg, [], { skip: ['t1'] }).id, 't2');
  const one = mergedView([{ id: 't1', members: ['a1', 'a2', 'a3', 'a4', 'a5', 'a6'] }]);
  const fb = rankWalkin('', one, here('a1'), cfg, [], { beforeMerge: true });
  assert.equal(fb[0].id, 't1'); assert.equal(fb[0].overbooked, true);
  assert.equal(seatsFree(v, st, cfg, [], false), 6);
  assert.equal(seatsFree(v, st, cfg, [{ id: 'g', team: 't1', gone: true }], false), 6); // a walk-in who left holds no seat
  assert.equal(seatsFree(v, st, cfg, [], true), 5);
});
