// Step 6: fetch real PGCRs and check them.
//   * every referenceId from step 4: one completed run (when one was seen) plus the oldest run must report
//     activityDetails.mode == 82, modes containing 82, and referenceId == the hash.
//   * every legacy rule (LEGACY_RULES): the first and last Story-mode runs from step 5 must report the legacy mode
//     and the hash, and start before the cutoff.
// usage: node 6-verify.mjs [--env <.env>] [--data <dir>]
import { args, makeClient, readJson, writeJson, DUNGEON_MODE } from "./lib.mjs";

// Confirmed rule (CLAUDE.md): The Shattered Throne reported mode 2 (Story) until Lightfall.
export const LEGACY_RULES = [{ hash: 2032534090, mode: 2, before: "2023-02-21T00:00:00Z" }];

const { env, data } = args();
const b = makeClient(env, data);
const byHash = readJson(`${data}/history-by-hash.json`);
const legacy = readJson(`${data}/legacy-check.json`);

function summarize(r, expectHash, expectMode) {
  const g = r.Response;
  const d = g.activityDetails;
  return {
    instanceId: d.instanceId, period: g.period, mode: d.mode, modes: d.modes, referenceId: d.referenceId,
    directorActivityHash: d.directorActivityHash, directorEqualsReference: d.directorActivityHash === d.referenceId,
    distinctPlayers: new Set(g.entries.map((e) => e.player.destinyUserInfo.membershipId)).size,
    activityWasStartedFromBeginning: g.activityWasStartedFromBeginning ?? null, startingPhaseIndex: g.startingPhaseIndex ?? null,
    anyCompleted: g.entries.some((e) => e.values?.completed?.basic?.value === 1 && e.values?.completionReason?.basic?.value === 0),
    ok: d.mode === expectMode && d.referenceId === expectHash && (expectMode !== DUNGEON_MODE || d.modes.includes(DUNGEON_MODE)),
  };
}

const out = {};
let checked = 0;
let failures = 0;
for (const s of Object.values(byHash)) {
  const picks = [];
  const completed = s.samples.find((x) => x.completed);
  if (completed) picks.push(completed);
  const oldest = [...s.samples].sort((a, c) => a.period.localeCompare(c.period))[0];
  if (!picks.includes(oldest)) picks.push(oldest);
  out[s.referenceId] = [];
  for (const p of picks) {
    const r = await b.pgcr(p.instanceId);
    const v = r.ErrorCode === 1 ? summarize(r, s.referenceId, DUNGEON_MODE) : { instanceId: p.instanceId, error: r.ErrorStatus, ok: false };
    out[s.referenceId].push(v);
    checked++;
    if (!v.ok) failures++;
  }
}

const legacyOut = [];
for (const rule of LEGACY_RULES) {
  const h = legacy[`${rule.hash}|${rule.mode}`];
  if (!h) { console.error(`no ${rule.mode}-mode history found for ${rule.hash}`); failures++; continue; }
  const pgcrs = [];
  for (const id of [...new Set([h.sample, h.lastSample])]) {
    const r = await b.pgcr(id);
    const v = r.ErrorCode === 1 ? summarize(r, rule.hash, rule.mode) : { instanceId: id, error: r.ErrorStatus, ok: false };
    v.ok = v.ok && v.period < rule.before;
    pgcrs.push(v);
    checked++;
    if (!v.ok) failures++;
  }
  legacyOut.push({ ...rule, historyRuns: h.n, firstSeen: h.first, lastSeen: h.last, pgcrs });
  for (const v of pgcrs) console.log("legacy", rule.hash, v.instanceId, v.period, "mode=" + v.mode, "phase=" + v.startingPhaseIndex, "fresh=" + v.activityWasStartedFromBeginning, v.ok ? "OK" : "FAIL");
}

writeJson(`${data}/verified.json`, out);
writeJson(`${data}/verified-legacy.json`, legacyOut);
console.log("checked", checked, "PGCRs;", failures, "failures | new requests", b.calls());
if (failures) process.exit(1);
