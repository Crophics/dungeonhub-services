// Step 1: download the current manifest's activity, activity-mode and activity-modifier definitions.
// usage: node 1-fetch-manifest.mjs [--env <.env>] [--data <dir>]
import { writeFileSync } from "node:fs";
import { args, bungieKey, writeJson } from "./lib.mjs";

const { env, data } = args();
const key = bungieKey(env);
const headers = { "X-API-Key": key };
const res = await fetch("https://www.bungie.net/Platform/Destiny2/Manifest/", { headers });
const manifest = await res.json();
if (manifest.ErrorCode !== 1) throw new Error(`Manifest request failed: HTTP ${res.status} ${manifest.ErrorStatus}`);
const paths = manifest.Response.jsonWorldComponentContentPaths.en;
console.log("manifest version", manifest.Response.version);

for (const name of ["DestinyActivityDefinition", "DestinyActivityModeDefinition", "DestinyActivityModifierDefinition"]) {
  const r = await fetch("https://www.bungie.net" + paths[name], { headers });
  if (!r.ok) throw new Error(`${name}: HTTP ${r.status}`);
  const text = await r.text();
  writeFileSync(`${data}/${name}.json`, text);
  console.log(name, (text.length / 1e6).toFixed(1), "MB");
}
writeJson(`${data}/manifest-meta.json`, {
  version: manifest.Response.version,
  activityPath: paths.DestinyActivityDefinition,
  fetchedAt: new Date().toISOString(),
});
