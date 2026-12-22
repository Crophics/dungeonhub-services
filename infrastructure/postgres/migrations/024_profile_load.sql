-- Loading of profiles somebody opened. Hermes reads the player's Bungie history once, keeps the runs that are not
-- stored yet in profile_load_run, and fetches them ahead of the background history, shared fairly between the
-- open profiles. Rows go away once a run is stored, so this holds only work in progress.
CREATE TABLE IF NOT EXISTS "core"."profile_load" (
    "membership_id" BIGINT PRIMARY KEY,
    "requested_at" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- moves while somebody has the profile open; loads nobody is watching give way to those somebody is
    "last_viewed_at" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    "reading_since" TIMESTAMPTZ,
    "history_read_at" TIMESTAMPTZ,
    "finished_at" TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS "idx_profile_load_unfinished" ON "core"."profile_load" ("last_viewed_at")
    WHERE "finished_at" IS NULL;

CREATE TABLE IF NOT EXISTS "core"."profile_load_run" (
    "membership_id" BIGINT NOT NULL,
    "instance_id" BIGINT NOT NULL,
    "hash" BIGINT NOT NULL,
    "date_started" TIMESTAMPTZ NOT NULL,
    -- this player finished the run, by the same rule as instance_player.completed
    "completed" BOOLEAN NOT NULL,
    "time_played_seconds" INTEGER NOT NULL DEFAULT 0,
    "queued_at" TIMESTAMPTZ,
    "fetched_at" TIMESTAMPTZ,
    PRIMARY KEY ("membership_id", "instance_id")
);
CREATE INDEX IF NOT EXISTS "idx_profile_load_run_instance" ON "core"."profile_load_run" ("instance_id");
CREATE INDEX IF NOT EXISTS "idx_profile_load_run_next" ON "core"."profile_load_run"
    ("membership_id", "completed" DESC, "date_started" DESC) WHERE "queued_at" IS NULL AND "fetched_at" IS NULL;
CREATE INDEX IF NOT EXISTS "idx_profile_load_run_outstanding" ON "core"."profile_load_run" ("queued_at")
    WHERE "queued_at" IS NOT NULL AND "fetched_at" IS NULL;
CREATE INDEX IF NOT EXISTS "idx_profile_load_run_fetched" ON "core"."profile_load_run" ("fetched_at")
    WHERE "fetched_at" IS NOT NULL;

-- One row: how many runs a second profile loading manages, measured while it is busy (used for the time estimate)
CREATE TABLE IF NOT EXISTS "core"."profile_load_speed" (
    "id" BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK ("id"),
    "runs_per_second" DOUBLE PRECISION NOT NULL,
    "updated_at" TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO "core"."profile_load_speed" ("runs_per_second") VALUES (10) ON CONFLICT DO NOTHING;

GRANT SELECT ON "core"."profile_load", "core"."profile_load_run", "core"."profile_load_speed" TO "readonly";
