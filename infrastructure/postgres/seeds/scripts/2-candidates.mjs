// Step 2: list every manifest activity that could be a dungeon.
// Mode fields alone are not enough: Vesper's Host, Sundered Doctrine and the Explorer/Ultimatum/Eternity variants
// carry no mode fields, only activityTypeHash 608898761 (Dungeon). Conversely, two Crota's End raid hashes are
// wrongly marked directActivityModeType 82.
// usage: node 2-candidates.mjs [--data <dir>]
import { args, readJson, writeJson, DUNGEON_MODE, DUNGEON_ACTIVITY_TYPE_HASH } from "./lib.mjs";

const { data } = args();
const defs = readJson(`${data}/DestinyActivityDefinition.json`);
const out = [];
for (const d of Object.values(defs)) {
  const direct82 = d.directActivityModeType === DUNGEON_MODE;
  const list82 = (d.activityModeTypes || []).includes(DUNGEON_MODE);
  const typeDungeon = d.activityTypeHash === DUNGEON_ACTIVITY_TYPE_HASH;
  if (!direct82 && !list82 && !typeDungeon) continue;
  out.push({
    hash: d.hash, name: d.displayProperties?.name, parent: d.originalDisplayProperties?.name,
    direct82, list82, typeDungeon, activityTypeHash: d.activityTypeHash,
    maxParty: d.matchmaking?.maxParty, matchmade: d.matchmaking?.isMatchmade,
  });
}
out.sort((a, b) => (a.parent || "").localeCompare(b.parent || "") || (a.name || "").localeCompare(b.name || ""));
writeJson(`${data}/candidates.json`, out);
console.log("candidates:", out.length);
for (const o of out) {
  console.log(String(o.hash).padEnd(11), (o.name || "(unnamed)").padEnd(44), "mode82=" + (o.direct82 ? "Y" : "-"),
    "type=" + (o.typeDungeon ? "DUNGEON" : o.activityTypeHash), "party=" + o.maxParty);
}
