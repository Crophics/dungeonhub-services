// Shared helpers for the dungeon manifest audit (see README.md).
// Reads BUNGIE_API_KEY from a .env file and never prints it. Every Bungie response that is final
// (success, PGCR not found, privacy restricted) is cached on disk, so re-runs make no new requests.
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
export const SERVICES_ROOT = resolve(here, "../../../..");
export const DEFAULT_ENV = resolve(SERVICES_ROOT, ".env");
export const DEFAULT_DATA = resolve(SERVICES_ROOT, ".raidhub/manifest-audit");
export const SEED_FILE = resolve(SERVICES_ROOT, "infrastructure/postgres/seeds/dungeons.json");

export const DUNGEON_MODE = 82;
export const DUNGEON_ACTIVITY_TYPE_HASH = 608898761;

/** Parses `--env <path> --data <dir>` (both optional). */
export function args() {
  const a = process.argv.slice(2);
  const get = (flag, fallback) => { const i = a.indexOf(flag); return i >= 0 ? resolve(a[i + 1]) : fallback; };
  const data = get("--data", DEFAULT_DATA);
  mkdirSync(`${data}/cache`, { recursive: true });
  return { env: get("--env", DEFAULT_ENV), data };
}

export const readJson = (path) => JSON.parse(readFileSync(path, "utf8"));
export const writeJson = (path, value, indent = 2) => writeFileSync(path, JSON.stringify(value, null, indent) + "\n");

export function bungieKey(envPath) {
  const line = readFileSync(envPath, "utf8").split(/\r?\n/).find((l) => /^\s*BUNGIE_API_KEY\s*=/.test(l));
  if (!line) throw new Error(`BUNGIE_API_KEY not found in ${envPath}`);
  let v = line.split("=").slice(1).join("=").trim();
  const q = v.match(/^"([^"]*)"/) || v.match(/^'([^']*)'/);
  v = q ? q[1] : v.replace(/\s+#.*$/, "").trim();
  if (!v || /^YOUR_/.test(v)) throw new Error("BUNGIE_API_KEY is not set");
  return v;
}

/** Throttled (default 8 req/s), disk-cached Bungie GET client. */
export function makeClient(envPath, dataDir, rps = 8) {
  const key = bungieKey(envPath);
  let last = 0;
  let calls = 0;
  async function get(url) {
    const f = `${dataDir}/cache/${createHash("sha1").update(url).digest("hex")}.json`;
    if (existsSync(f)) return JSON.parse(readFileSync(f, "utf8"));
    const wait = last + 1000 / rps - Date.now();
    if (wait > 0) await new Promise((r) => setTimeout(r, wait));
    last = Date.now();
    calls++;
    for (let attempt = 0; attempt < 4; attempt++) {
      const res = await fetch(url, { headers: { "X-API-Key": key } });
      let body;
      try { body = await res.json(); } catch { body = { ErrorCode: -res.status, ErrorStatus: "NonJson" }; }
      if (body.ErrorCode === 36 || body.ErrorCode === 51 || res.status >= 500) { // throttled / transient
        await new Promise((r) => setTimeout(r, 2000 * (attempt + 1)));
        continue;
      }
      const keep = { ErrorCode: body.ErrorCode, ErrorStatus: body.ErrorStatus, Response: body.Response };
      if ([1, 1653, 1665].includes(body.ErrorCode)) writeFileSync(f, JSON.stringify(keep));
      return keep;
    }
    return { ErrorCode: -1, ErrorStatus: "RetriesExhausted" };
  }
  return {
    get,
    calls: () => calls,
    pgcr: (id) => get(`https://stats.bungie.net/Platform/Destiny2/Stats/PostGameCarnageReport/${id}/`),
    profile: (t, m) => get(`https://www.bungie.net/Platform/Destiny2/${t}/Profile/${m}/?components=100`),
    history: (t, m, c, page, mode = DUNGEON_MODE) =>
      get(`https://www.bungie.net/Platform/Destiny2/${t}/Account/${m}/Character/${c}/Stats/Activities/?mode=${mode}&count=250&page=${page}`),
  };
}

/** Folds one history row into the per-referenceId summary used by later steps. */
export function addHistoryRow(byHash, a) {
  const d = a.activityDetails;
  const k = String(d.referenceId);
  const s = (byHash[k] ??= { referenceId: d.referenceId, directorHashes: {}, modes: {}, count: 0, first: a.period, last: a.period, samples: [] });
  s.count++;
  s.directorHashes[d.directorActivityHash] = (s.directorHashes[d.directorActivityHash] || 0) + 1;
  s.modes[d.mode] = (s.modes[d.mode] || 0) + 1;
  if (a.period < s.first) s.first = a.period;
  if (a.period > s.last) s.last = a.period;
  const completed = a.values?.completed?.basic?.value === 1 && a.values?.completionReason?.basic?.value === 0;
  if (s.samples.length < 6 || (completed && !s.samples.some((x) => x.completed))) {
    s.samples.push({ instanceId: d.instanceId, period: a.period, completed, players: a.values?.playerCount?.basic?.value });
  }
}

/** Pages a character's history for one mode until it runs out, calling onRow for each activity. */
export async function crawlCharacter(b, t, m, c, mode, onRow, maxPages = 40) {
  for (let page = 0; page < maxPages; page++) {
    const h = await b.history(t, m, c, page, mode);
    if (h.ErrorCode !== 1) return false;
    const acts = h.Response?.activities || [];
    for (const a of acts) onRow(a);
    if (acts.length < 250) break;
  }
  return true;
}
