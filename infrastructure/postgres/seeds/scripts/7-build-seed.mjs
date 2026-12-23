// Step 7: build seeds/dungeons.json from the verified data. Refuses to write if any mapped hash is missing from
// the manifest, has the wrong parent or type, lacks a verified PGCR, or carries modifiers that contradict its version.
// usage: node 7-build-seed.mjs [--data <dir>] [--out <file>]
import { args, readJson, writeJson, SEED_FILE, DUNGEON_MODE, DUNGEON_ACTIVITY_TYPE_HASH } from "./lib.mjs";
import { resolve } from "node:path";

const { data } = args();
const argv = process.argv.slice(2);
const outFile = argv.includes("--out") ? resolve(argv[argv.indexOf("--out") + 1]) : SEED_FILE;

const defs = readJson(`${data}/DestinyActivityDefinition.json`);
const mods = readJson(`${data}/DestinyActivityModifierDefinition.json`);
const verified = readJson(`${data}/verified.json`);
const verifiedLegacy = readJson(`${data}/verified-legacy.json`);
const hist = readJson(`${data}/history-by-hash.json`);
const meta = readJson(`${data}/manifest-meta.json`);

// version_definition ids. 64-66 are the Rite of the Nine tiers (March-July 2025); they share the parent dungeon's
// activity_id, so they count toward that dungeon's clears, but stay separate versions for leaderboards and tags.
const STANDARD = 1, MASTER = 4, CONTEST = 32, EXPLORER = 64, ETERNITY = 65, ULTIMATUM = 66;
const VERSIONS = [
  { id: STANDARD, name: "Standard", path: "normal" },
  { id: MASTER, name: "Master", path: "master" },
  { id: CONTEST, name: "Contest", path: "contest" },
  { id: EXPLORER, name: "Explorer", path: "explorer" },
  { id: ETERNITY, name: "Eternity", path: "eternity" },
  { id: ULTIMATUM, name: "Ultimatum", path: "ultimatum" },
];
const versionName = Object.fromEntries(VERSIONS.map((v) => [v.id, v.name]));

// [id, name (manifest originalDisplayProperties.name), path, release (launch reset 17:00 UTC), contest_end (launch + 48h, Contest Mode dungeons only)]
const DUNGEONS = [
  [1, "The Shattered Throne", "shatteredthrone", "2018-09-25T17:00:00Z", null],
  [2, "Pit of Heresy", "pitofheresy", "2019-10-29T17:00:00Z", null],
  [3, "Prophecy", "prophecy", "2020-06-09T17:00:00Z", null],
  [4, "Grasp of Avarice", "graspofavarice", "2021-12-07T17:00:00Z", null],
  [5, "Duality", "duality", "2022-05-27T17:00:00Z", null],
  [6, "Spire of the Watcher", "spireofthewatcher", "2022-12-09T17:00:00Z", null],
  [7, "Ghosts of the Deep", "ghostsofthedeep", "2023-05-26T17:00:00Z", null],
  [8, "Warlord's Ruin", "warlordsruin", "2023-12-01T17:00:00Z", null],
  [9, "Vesper's Host", "vespershost", "2024-10-11T17:00:00Z", "2024-10-13T17:00:00Z"],
  [10, "Sundered Doctrine", "sundereddoctrine", "2025-02-07T17:00:00Z", "2025-02-09T17:00:00Z"],
  [11, "Equilibrium", "equilibrium", "2025-12-13T17:00:00Z", "2025-12-15T17:00:00Z"],
];

// hash -> [activity_id, version_id, is_world_first]. is_world_first = the launch-version hash ranked by the
// Contest / Day-One board: the Contest hash when one exists, otherwise the Standard hash in use at launch.
const HASHES = {
  2032534090: [1, STANDARD, true],
  1375089621: [2, STANDARD, true], 2582501063: [2, STANDARD, false],
  785700673: [2, MASTER, false],
  4148187374: [3, STANDARD, true], 1077850348: [3, STANDARD, false],
  3637651331: [3, EXPLORER, false], 1788465402: [3, EXPLORER, false], 715153594: [3, ETERNITY, false], 3193125350: [3, ULTIMATUM, false],
  4078656646: [4, STANDARD, true], 3774021532: [4, MASTER, false], 1112917203: [4, MASTER, false],
  2823159265: [5, STANDARD, true], 1668217731: [5, MASTER, false], 3012587626: [5, MASTER, false],
  1262462921: [6, STANDARD, true], 1801496203: [6, MASTER, false], 2296818662: [6, MASTER, false],
  1225969316: [6, EXPLORER, false], 943878085: [6, EXPLORER, false], 4046934917: [6, ETERNITY, false], 3339002067: [6, ULTIMATUM, false],
  313828469: [7, STANDARD, true], 2716998124: [7, MASTER, false],
  1094262727: [7, EXPLORER, false], 4190119662: [7, EXPLORER, false], 2961030534: [7, ETERNITY, false], 124340010: [7, ULTIMATUM, false],
  2004855007: [8, STANDARD, true], 2534833093: [8, MASTER, false],
  300092127: [9, STANDARD, false], 4293676253: [9, MASTER, false], 1915770060: [9, CONTEST, true],
  3834447244: [10, STANDARD, false], 3521648250: [10, MASTER, false], 247869137: [10, CONTEST, true],
  2727361621: [11, STANDARD, false], 1754635208: [11, CONTEST, true],
};
// Real dungeon hashes with runs that are deliberately not ingested yet: hash -> why.
const PENDING = {
  785700678: "Expert difficulty (Expert Modifiers, Match Game, Champion Foes). There is no Expert version, and it is neither Standard nor Master.",
  3492566689: "Has the Contest Mode modifier but is played after contest_end. As Contest, late runs would show a Contest badge on their PGCR page and join the team first-clear board.",
};
// Manifest display-name suffix each tier hash must carry ("Prophecy: Explorer (Matchmade)" -> Explorer).
const TIER_SUFFIX = { [EXPLORER]: /: Explorer( \(Matchmade\))?$/, [ETERNITY]: /: Eternity$/, [ULTIMATUM]: /: Ultimatum$/ };

const modNames = (h) => [...new Set((defs[h].modifiers || [])
  .map((x) => mods[x.activityModifierHash]?.displayProperties?.name)
  .filter((n) => /contest mode$|master modifiers|match game|champion foes/i.test(n || "")))];

const errors = [];
const evidence = {};
for (const [h, [aid, vid]] of Object.entries(HASHES)) {
  const d = defs[h];
  if (!d) { errors.push(`${h}: not in manifest`); continue; }
  const dungeon = DUNGEONS.find((x) => x[0] === aid);
  if (d.originalDisplayProperties.name !== dungeon[1]) errors.push(`${h}: manifest parent "${d.originalDisplayProperties.name}" != "${dungeon[1]}"`);
  if (d.activityTypeHash !== DUNGEON_ACTIVITY_TYPE_HASH) errors.push(`${h}: activityTypeHash is not Dungeon`);
  const pgcrs = (verified[h] || []).filter((x) => x.ok);
  if (!pgcrs.length) errors.push(`${h}: no verified PGCR`);
  const mn = modNames(h);
  if (vid === CONTEST && !mn.some((n) => /contest mode/i.test(n))) errors.push(`${h}: Contest without Contest Mode modifier`);
  if (vid === MASTER && !mn.some((n) => /master modifiers|match game/i.test(n))) errors.push(`${h}: Master without master modifiers`);
  if ((vid === STANDARD || TIER_SUFFIX[vid]) && mn.length) errors.push(`${h}: ${versionName[vid]} with difficulty modifiers ${mn}`);
  if (TIER_SUFFIX[vid] && !TIER_SUFFIX[vid].test(d.displayProperties.name)) errors.push(`${h}: "${d.displayProperties.name}" is not a ${versionName[vid]} variant`);
  const hs = hist[h];
  evidence[h] = {
    manifestName: d.displayProperties.name, dungeon: dungeon[1], version: versionName[vid],
    manifest: { directActivityModeType: d.directActivityModeType ?? null, activityModeTypes: d.activityModeTypes ?? [], activityTypeHash: d.activityTypeHash, maxParty: d.matchmaking?.maxParty, difficultyModifiers: mn },
    history: { runs: hs.count, firstSeen: hs.first, lastSeen: hs.last, modes: Object.keys(hs.modes).map(Number), directorActivityHashEqualsReferenceId: Object.keys(hs.directorHashes).every((k) => k === h) },
    pgcrs: pgcrs.map((x) => ({ instanceId: x.instanceId, period: x.period, mode: x.mode, modes: x.modes, referenceId: x.referenceId, directorActivityHash: x.directorActivityHash, distinctPlayers: x.distinctPlayers, activityWasStartedFromBeginning: x.activityWasStartedFromBeginning })),
  };
}
const legacyByHash = {};
for (const rule of verifiedLegacy) {
  if (!HASHES[rule.hash]) errors.push(`legacy rule for unmapped hash ${rule.hash}`);
  if (!rule.pgcrs.length || !rule.pgcrs.every((p) => p.ok)) errors.push(`legacy rule ${rule.hash}/mode ${rule.mode}: PGCRs not verified`);
  legacyByHash[rule.hash] = rule;
  if (evidence[rule.hash]) {
    evidence[rule.hash].legacyMode = { mode: rule.mode, before: rule.before, historyRuns: rule.historyRuns, firstSeen: rule.firstSeen, lastSeen: rule.lastSeen,
      pgcrs: rule.pgcrs.map((p) => ({ instanceId: p.instanceId, period: p.period, mode: p.mode, modes: p.modes, referenceId: p.referenceId, startingPhaseIndex: p.startingPhaseIndex })) };
  }
}
if (errors.length) { console.error(errors.join("\n")); process.exit(1); }

const unverified = [];
const pending = [];
const notDungeon = [];
for (const d of Object.values(defs)) {
  const candidate = d.directActivityModeType === DUNGEON_MODE || (d.activityModeTypes || []).includes(DUNGEON_MODE) || d.activityTypeHash === DUNGEON_ACTIVITY_TYPE_HASH;
  if (!candidate || HASHES[d.hash]) continue;
  const row = { hash: d.hash, name: d.displayProperties?.name || "(unnamed)", maxParty: d.matchmaking?.maxParty };
  if (d.activityTypeHash !== DUNGEON_ACTIVITY_TYPE_HASH) notDungeon.push({ ...row, reason: "manifest marks directActivityModeType 82 but activityTypeHash is Raid (2043403989) and maxParty 6; this is the Crota's End raid" });
  else if (PENDING[d.hash]) pending.push({ ...row, reason: PENDING[d.hash] });
  else unverified.push(row);
}

// Splash art: the manifest pgcrImage of each dungeon's launch hash (is_world_first), served from www.bungie.net.
const pgcrImage = {};
for (const [h, [aid, , wf]] of Object.entries(HASHES)) {
  if (!wf) continue;
  const img = defs[h]?.pgcrImage;
  if (!img || !img.startsWith("/img/")) errors.push(`${h}: no manifest pgcrImage`);
  else pgcrImage[aid] = img;
}
for (const [id] of DUNGEONS) if (!pgcrImage[id] && !errors.some((e) => e.includes("pgcrImage"))) errors.push(`activity ${id}: no launch hash for pgcrImage`);
if (errors.length) { console.error(errors.join("\n")); process.exit(1); }

const historyRows = Object.values(hist).reduce((n, s) => n + s.count, 0);
const pgcrCount = Object.values(verified).flat().length + verifiedLegacy.reduce((n, r) => n + r.pgcrs.length, 0);
const st = legacyByHash[2032534090];
const seed = {
  _meta: {
    description: "DungeonHub dungeon definitions. Every activity_version hash below was taken from the Bungie manifest and confirmed against real PGCRs. Regenerate with seeds/scripts (see README.md) rather than hand-editing hashes (CLAUDE.md).",
    manifestVersion: meta.version, manifestActivityDefinitionPath: meta.activityPath, generatedAt: new Date().toISOString(),
    method: [
      `Candidates: DestinyActivityDefinition where directActivityModeType == ${DUNGEON_MODE}, activityModeTypes contains ${DUNGEON_MODE}, or activityTypeHash == ${DUNGEON_ACTIVITY_TYPE_HASH} (Dungeon). Mode-only filtering misses Vesper's Host, Sundered Doctrine and the Explorer/Eternity/Ultimatum variants, whose manifest entries carry no mode fields.`,
      `Real usage: GetActivityHistory(mode=${DUNGEON_MODE}) for the crawled players; ${historyRows} history rows over ${Object.keys(hist).length} distinct referenceIds.`,
      `Verification: ${pgcrCount} GetPostGameCarnageReport responses. Every mapped hash has PGCRs with mode == ${DUNGEON_MODE}, modes containing ${DUNGEON_MODE}, and referenceId == hash; directorActivityHash == referenceId in every PGCR and history row.`,
      "Version: Contest = manifest 'Contest Mode' modifier. Master = 'Master Modifiers' (or 'Match Game' + 'Champion Foes' pre-2023). Standard = no difficulty modifiers. Explorer / Eternity / Ultimatum = the Rite of the Nine tier named in the manifest (Explorer includes the matchmade variant).",
      "release_date: launch reset (17:00 UTC) on the day of the earliest observed run. contest_end: release_date + 48h, only for dungeons with a Contest Mode hash.",
    ],
    rules: [
      `Ingest a PGCR when its resolved hash is listed in activity_version and activityDetails.mode == ${DUNGEON_MODE}, or when the row's legacy_mode matches activityDetails.mode and the run started before legacy_mode_before.`,
      st ? `The Shattered Throne (2032534090) reported mode ${st.mode} (Story) until ${st.lastSeen}: ${st.historyRuns} such runs in the sampled histories (first ${st.firstSeen}). Its legacy_mode is ${st.mode}, accepted before ${st.before}.` : null,
      "Explorer (64), Eternity (65) and Ultimatum (66) are Rite of the Nine tiers. They share the parent dungeon's activity_id, so they count toward that dungeon's clears, but they are separate versions, never Standard, Master or Contest.",
    ].filter(Boolean),
    notes: [
      "Sundered Doctrine's Contest hash 247869137 was also used on 2025-02-22/23, after contest_end. Contest tagging must require date_started < contest_end, not the version alone.",
      "release_date_override is unset, so team first-clear times for later versions are measured from the dungeon's launch.",
      "splash_path reuses path for a splash CDN (CDN_SPLASH_BASE_URL). pgcr_image is the manifest pgcrImage of the launch hash, used as the splash art when no CDN is configured.",
    ],
    excludedNotDungeons: notDungeon,
    excludedPendingDecision: pending,
    excludedManifestOnlyNoPgcr: unverified,
  },
  steps: [
    { step: 1, tables: {
      version_definition: VERSIONS.map((v) => ({ id: v.id, name: v.name, associated_activity_id: null, path: v.path, is_challenge_mode: false })),
      activity_definition: DUNGEONS.map(([id, name, path, release, contest]) => ({ id, name, is_sunset: false, is_raid: false, is_dungeon: true, path, release_date: release, contest_end: contest, week_one_end: null, milestone_hash: null, splash_path: path, pgcr_image: pgcrImage[id] })),
    } },
    { step: 2, tables: {
      activity_version: Object.entries(HASHES).map(([h, [aid, vid, wf]]) => ({
        hash: Number(h), activity_id: aid, version_id: vid, is_world_first: wf,
        legacy_mode: legacyByHash[h]?.mode ?? null, legacy_mode_before: legacyByHash[h]?.before ?? null,
      })).sort((a, b) => a.activity_id - b.activity_id || a.version_id - b.version_id || a.hash - b.hash),
    } },
  ],
  verification: evidence,
};
writeJson(outFile, seed);
const count = (v) => Object.values(HASHES).filter((x) => x[1] === v).length;
console.log("wrote", outFile, "| dungeons", DUNGEONS.length, "| hashes", Object.keys(HASHES).length,
  VERSIONS.map((v) => `${v.name} ${count(v.id)}`).join(", "), "| legacy rules", verifiedLegacy.length,
  "| excluded: manifest-only", unverified.length, "pending", pending.length, "not-dungeon", notDungeon.length);
