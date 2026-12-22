-- DungeonHub: per-hash legacy activity mode.
-- Ingest normally requires activityDetails.mode == 82 (Dungeon). Some dungeons reported another mode in older eras:
-- The Shattered Throne reported mode 2 (Story) until Lightfall. A row with legacy_mode set also accepts PGCRs whose
-- mode equals legacy_mode when the run started before legacy_mode_before. Verified against real PGCRs; see
-- seeds/dungeons.json (_meta.rules and verification) and CLAUDE.md.

ALTER TABLE "definitions"."activity_version"
    ADD COLUMN "legacy_mode" SMALLINT,
    ADD COLUMN "legacy_mode_before" TIMESTAMPTZ(0),
    ADD CONSTRAINT "activity_version_legacy_mode_chk"
        CHECK (("legacy_mode" IS NULL) = ("legacy_mode_before" IS NULL));

COMMENT ON COLUMN "definitions"."activity_version"."legacy_mode" IS
    'Bungie activityDetails.mode also accepted for this hash (besides 82) when the run started before legacy_mode_before.';

-- Databases seeded before this migration already have the row; fresh databases get it from the seed.
UPDATE "definitions"."activity_version"
SET "legacy_mode" = 2, "legacy_mode_before" = '2023-02-21T00:00:00Z'
WHERE "hash" = 2032534090;
