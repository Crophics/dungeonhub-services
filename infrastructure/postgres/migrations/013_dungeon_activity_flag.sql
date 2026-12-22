-- DungeonHub: dungeon activity flag.
-- Adds is_dungeon to activity_definition. is_raid stays (now defaulting to false) until the Go Services and
-- the API stop reading it; drop it in a later migration once nothing selects it (ClickHouse's PostgreSQL-engine
-- `activity` table also maps it).

ALTER TABLE "definitions"."activity_definition"
    ADD COLUMN "is_dungeon" BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE "definitions"."activity_definition"
    ALTER COLUMN "is_raid" SET DEFAULT false;

COMMENT ON COLUMN "definitions"."activity_definition"."is_dungeon" IS
    'True for dungeon activities (Bungie activityModeType 82). Leaderboards and stats filter on this.';
COMMENT ON COLUMN "definitions"."activity_definition"."is_raid" IS
    'Legacy RaidHub flag. Always false for dungeons. Kept until Services/API stop reading it.';
COMMENT ON COLUMN "definitions"."activity_definition"."week_one_end" IS
    'Legacy raid world-first window. NULL for dungeons; the Contest / Day-One board uses contest_end / day_one_end.';
COMMENT ON COLUMN "definitions"."activity_version"."is_world_first" IS
    'Launch-version hash ranked by the dungeon Contest / Day-One board: the Contest hash when one exists, else the Standard hash in use at launch.';
