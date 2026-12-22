// Step 3: find the newest PGCR id (binary search on existence), then scan back for a recent raid PGCR and two
// dungeon PGCRs whose players seed the history crawl.
// usage: node 3-find-latest.mjs [--env <.env>] [--data <dir>]
import { args, makeClient, writeJson, DUNGEON_MODE } from "./lib.mjs";

const { env, data } = args();
const b = makeClient(env, data);
const exists = async (id) => {
  for (let k = 0; k < 5; k++) if ((await b.pgcr(id + BigInt(k))).ErrorCode === 1) return true;
  return false;
};

let lo = 1n;
let hi = 1n << 33n;
while (await exists(hi)) { lo = hi; hi *= 2n; }
if (!(await exists(lo))) { lo = 10_000_000_000n; if (!(await exists(lo))) throw new Error("no anchor PGCR found"); }
while (hi - lo > 50n) { const mid = (lo + hi) / 2n; if (await exists(mid)) lo = mid; else hi = mid; }
console.log("approx latest PGCR id:", lo.toString());

const found = { raid: null, dungeon: [], modes: {} };
for (let id = lo - 2000n; id > lo - 2400n; id--) {
  const r = await b.pgcr(id);
  if (r.ErrorCode !== 1) continue;
  const m = r.Response.activityDetails.mode;
  found.modes[m] = (found.modes[m] || 0) + 1;
  if (m === 4 && !found.raid) found.raid = id.toString();
  if (m === DUNGEON_MODE) found.dungeon.push(id.toString());
  if (found.raid && found.dungeon.length >= 2) break;
}
console.log("raid", found.raid, "dungeon", found.dungeon.join(","), "| new requests", b.calls());
writeJson(`${data}/latest.json`, { latest: lo.toString(), ...found });
