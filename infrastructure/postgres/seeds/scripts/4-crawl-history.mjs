// Step 4: crawl real dungeon history (GetActivityHistory mode=82) and group it by referenceId.
//   Round 1: every player in the PGCRs found by step 3.
//   Round 2: up to --new-players fireteam-mates from the oldest / rarest runs seen in round 1, to reach older eras
//            and rarely played versions.
//   Round 3: every player in the PGCRs given with --pgcrs, for hashes too rare for rounds 1 and 2 (the crawler logs
//            them as UNLISTED_DUNGEON_HASH).
// usage: node 4-crawl-history.mjs [--env <.env>] [--data <dir>] [--new-players 15] [--pgcrs <id,id,...>]
import { args, makeClient, readJson, writeJson, addHistoryRow, crawlCharacter, DUNGEON_MODE } from "./lib.mjs";

const { env, data } = args();
const argv = process.argv.slice(2);
const maxNew = Number(argv[argv.indexOf("--new-players") + 1] || 15) || 15;
const extraPgcrs = argv.includes("--pgcrs") ? argv[argv.indexOf("--pgcrs") + 1].split(",") : [];
const b = makeClient(env, data);
const latest = readJson(`${data}/latest.json`);
const byHash = {};
let rows = 0;

async function crawlPlayers(players) {
  for (const p of players) {
    const prof = await b.profile(p.t, p.m);
    for (const c of prof.Response?.profile?.data?.characterIds || []) p.chars.add(c);
    for (const c of p.chars) await crawlCharacter(b, p.t, p.m, c, DUNGEON_MODE, (a) => { rows++; addHistoryRow(byHash, a); });
  }
}
async function playersOf(instanceIds, skip, limit) {
  const out = new Map();
  for (const id of instanceIds) {
    if (out.size >= limit) break;
    const r = await b.pgcr(id);
    for (const e of r.Response?.entries || []) {
      const u = e.player.destinyUserInfo;
      if (skip.has(u.membershipId)) continue;
      if (!out.has(u.membershipId)) out.set(u.membershipId, { t: u.membershipType, m: u.membershipId, chars: new Set() });
      out.get(u.membershipId).chars.add(e.characterId);
      if (out.size >= limit) break;
    }
  }
  return out;
}

// Round 1
const round1 = await playersOf([latest.raid, ...latest.dungeon], new Set(), Infinity);
await crawlPlayers(round1.values());
console.log("round 1: players", round1.size, "| rows", rows);

// Round 2 (players already seen in the step-3 PGCRs, including the newest one, are skipped)
const known = new Set((await playersOf([latest.latest, latest.raid, ...latest.dungeon], new Set(), Infinity)).keys());
const seedIds = new Set();
for (const s of Object.values(byHash)) {
  [...s.samples].sort((a, b2) => a.period.localeCompare(b2.period)).slice(0, s.count < 60 ? 6 : 2).forEach((x) => seedIds.add(x.instanceId));
}
const round2 = await playersOf(seedIds, known, maxNew);
await crawlPlayers(round2.values());
console.log("round 2: new players", round2.size, "| total rows", rows, "| distinct referenceIds", Object.keys(byHash).length, "| new requests", b.calls());

// Round 3
const crawled = new Set([...round1.keys(), ...round2.keys()]);
const round3 = await playersOf(extraPgcrs, crawled, Infinity);
await crawlPlayers(round3.values());
if (extraPgcrs.length) console.log("round 3: new players", round3.size, "| total rows", rows, "| distinct referenceIds", Object.keys(byHash).length, "| new requests", b.calls());
writeJson(`${data}/history-by-hash.json`, byHash);
