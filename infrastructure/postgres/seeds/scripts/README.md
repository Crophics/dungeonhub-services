# Dungeon manifest audit

Builds `../dungeons.json` from the Bungie manifest and real PGCRs. Never hand-type hashes (see `CLAUDE.md`).

Requires Node 20+ and `BUNGIE_API_KEY` in `Services/.env`. Working data and a cache of every Bungie response go to
`Services/.raidhub/manifest-audit/` (git-ignored), so re-running a step makes no new requests. All scripts accept
`--env <path>` and `--data <dir>`.

Run from `Services/`:

| Step | Command | Output |
|---|---|---|
| 1 | `node infrastructure/postgres/seeds/scripts/1-fetch-manifest.mjs` | Activity, mode and modifier definitions plus `manifest-meta.json` |
| 2 | `node infrastructure/postgres/seeds/scripts/2-candidates.mjs` | `candidates.json`: mode 82 **or** Dungeon `activityTypeHash` 608898761 |
| 3 | `node infrastructure/postgres/seeds/scripts/3-find-latest.mjs` | `latest.json`: newest PGCR id plus recent raid/dungeon PGCRs |
| 4 | `node infrastructure/postgres/seeds/scripts/4-crawl-history.mjs [--new-players 15] [--pgcrs <id,id>]` | `history-by-hash.json`: real mode-82 history grouped by `referenceId` |
| 5 | `node infrastructure/postgres/seeds/scripts/5-legacy-check.mjs` | `legacy-check.json`: dungeon runs reported under Story mode (2) |
| 6 | `node infrastructure/postgres/seeds/scripts/6-verify.mjs` | `verified.json`, `verified-legacy.json`: PGCR checks; exits 1 on any failure |
| 7 | `node infrastructure/postgres/seeds/scripts/7-build-seed.mjs` | `../dungeons.json`; refuses to write if a mapped hash fails a check |

Then load it: `go run ./infrastructure/postgres/migrate/` and `go run ./tools/seed/`. The seed tool inserts with
`ON CONFLICT DO NOTHING`, so changing an existing row needs a migration (as `017` does for the legacy-mode columns).

## Adding a dungeon or version

1. Re-run steps 1-6 (step 3 finds recent players, step 4 picks up their runs of the new hashes).
   For a rare hash, pass step 4 the run IDs the crawler logged as `UNLISTED_DUNGEON_HASH` with `--pgcrs`.
2. Add the dungeon to `DUNGEONS` and its hashes to `HASHES` in `7-build-seed.mjs`. A new legacy-mode rule goes in
   `LEGACY_RULES` in `6-verify.mjs`.
3. Run step 7 and review the diff of `dungeons.json`.
