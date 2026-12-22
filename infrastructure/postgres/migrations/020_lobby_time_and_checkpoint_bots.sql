-- Checkpoint bots and lobby time.
--
-- flagging.checkpoint_bot records accounts that tools/flag-checkpoint-bots identified by behaviour: nearly all of
-- their time spent in lobbies of more than 25 players, many hours per lobby. Those accounts get cheat_level 2,
-- which takes them off every leaderboard. Level 2 does not cascade: their runs stay unflagged, so the real
-- fireteams who completed from their checkpoints keep their clears (CLAUDE.md D3).
CREATE TABLE "flagging"."checkpoint_bot" (
    "membership_id" BIGINT NOT NULL PRIMARY KEY REFERENCES "core"."player"("membership_id") ON DELETE CASCADE,
    "lobby_seconds" BIGINT NOT NULL,
    "total_seconds" BIGINT NOT NULL,
    "lobby_runs" INTEGER NOT NULL,
    "detected_at" TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    "updated_at" TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- In Dungeon Time no longer counts time spent passing through a lobby (more than 12 players) without completing
-- it; instance storage skips it from now on. Recompute the stored totals from the player rows (they are exactly
-- their sums), leaving that time out. Rerunning this gives the same result.
WITH totals AS (
    SELECT
        ip."membership_id",
        av."activity_id",
        SUM(ip."time_played_seconds") FILTER (WHERE ip."completed" OR i."player_count" <= 12) AS "seconds"
    FROM "core"."instance_player" ip
    JOIN "core"."instance" i ON i."instance_id" = ip."instance_id"
    JOIN "definitions"."activity_version" av ON av."hash" = i."hash"
    GROUP BY ip."membership_id", av."activity_id"
)
UPDATE "core"."player_stats" ps
SET "total_time_played_seconds" = COALESCE(t."seconds", 0)
FROM totals t
WHERE ps."membership_id" = t."membership_id"
    AND ps."activity_id" = t."activity_id"
    AND ps."total_time_played_seconds" IS DISTINCT FROM COALESCE(t."seconds", 0);

WITH totals AS (
    SELECT
        ip."membership_id",
        SUM(ip."time_played_seconds") FILTER (WHERE ip."completed" OR i."player_count" <= 12) AS "seconds"
    FROM "core"."instance_player" ip
    JOIN "core"."instance" i ON i."instance_id" = ip."instance_id"
    GROUP BY ip."membership_id"
)
UPDATE "core"."player" p
SET "total_time_played_seconds" = COALESCE(t."seconds", 0)
FROM totals t
WHERE p."membership_id" = t."membership_id"
    AND p."total_time_played_seconds" IS DISTINCT FROM COALESCE(t."seconds", 0);
