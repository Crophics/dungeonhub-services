// Step 5: find dungeon runs that did NOT report mode 82. Before Lightfall, The Shattered Throne reported
// mode 2 (Story). This crawls Story-mode history for the crawled players and records, per (referenceId, mode),
// the run count, first/last period and the instance ids of the first and last runs.
// usage: node 5-legacy-check.mjs [--env <.env>] [--data <dir>]
import { args, makeClient, readJson, writeJson, crawlCharacter } from "./lib.mjs";

const STORY_MODE = 2;
const { env, data } = args();
const b = makeClient(env, data);
const defs = readJson(`${data}/DestinyActivityDefinition.json`);
const byHash = readJson(`${data}/history-by-hash.json`);
const latest = readJson(`${data}/latest.json`);
const dungeonName = /shattered throne|pit of heresy|prophecy|grasp of avarice|duality|spire of the watcher|ghosts of the deep|warlord's ruin|vesper's host|sundered doctrine|equilibrium/i;

const players = new Map();
const seedIds = [latest.raid, ...latest.dungeon, ...Object.values(byHash).flatMap((s) => s.samples.map((x) => x.instanceId))];
for (const id of seedIds) {
  const r = await b.pgcr(id);
  for (const e of r.Response?.entries || []) {
    const u = e.player.destinyUserInfo;
    if (!players.has(u.membershipId)) players.set(u.membershipId, { t: u.membershipType, m: u.membershipId });
  }
  if (players.size >= 18) break;
}

const hits = {};
let rows = 0;
for (const p of players.values()) {
  const prof = await b.profile(p.t, p.m);
  for (const c of prof.Response?.profile?.data?.characterIds || []) {
    await crawlCharacter(b, p.t, p.m, c, STORY_MODE, (a) => {
      rows++;
      const d = a.activityDetails;
      const def = defs[d.referenceId];
      const name = def?.displayProperties?.name ?? `(not in manifest ${d.referenceId})`;
      if (!dungeonName.test(name) && def) return;
      const s = (hits[`${d.referenceId}|${d.mode}`] ??= { referenceId: d.referenceId, name, mode: d.mode, n: 0, first: a.period, last: a.period, sample: d.instanceId, lastSample: d.instanceId });
      s.n++;
      if (a.period < s.first) { s.first = a.period; s.sample = d.instanceId; }
      if (a.period > s.last) { s.last = a.period; s.lastSample = d.instanceId; }
    }, 12);
  }
}
writeJson(`${data}/legacy-check.json`, hits);
console.log("players", players.size, "| story-mode rows", rows, "| new requests", b.calls());
for (const s of Object.values(hits).filter((x) => dungeonName.test(x.name))) {
  console.log(s.referenceId, s.name, "mode=" + s.mode, "n=" + s.n, s.first, "..", s.last);
}
