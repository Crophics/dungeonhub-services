-- DungeonHub: leaderboards for 3-player dungeons.
--   * clan_leaderboard: weighted contest score decays from the 3rd member (one dungeon fireteam), not the 6th.
--   * team_activity_version_leaderboard: dungeon activities only, no Guided Games clause, instances with more than
--     3 players excluded (D3), at most 3 membership ids per entry.
--   * individual_raid_leaderboard -> individual_dungeon_leaderboard, filtered on is_dungeon (D5).
--   * world_first_contest_leaderboard -> dungeon_contest_leaderboard: the Contest / Day-One race (D4).
--     Same columns as before, so readers only change the relation name.

-- =============================================================================
-- CLAN LEADERBOARD
-- =============================================================================

DROP MATERIALIZED VIEW IF EXISTS "leaderboard"."clan_leaderboard";

CREATE MATERIALIZED VIEW "leaderboard"."clan_leaderboard" AS
WITH ranked_players AS (
    SELECT
        cm."group_id",
        p."membership_id",
        p."clears",
        p."fresh_clears",
        p."sherpas",
        p."total_time_played_seconds",
        p."wfr_score",
        ROW_NUMBER() OVER (PARTITION BY cm."group_id" ORDER BY p."wfr_score" DESC) AS rn
    FROM "clan"."clan_members" cm
    JOIN "core"."player" p USING ("membership_id")
    JOIN "clan"."clan" USING ("group_id")
)
SELECT
    rp."group_id",
    COUNT(rp."membership_id") AS "known_member_count",
    SUM(rp."clears") AS "clears",
    ROUND(AVG(rp."clears")) AS "average_clears",
    SUM(rp."fresh_clears") AS "fresh_clears",
    ROUND(AVG(rp."fresh_clears")) AS "average_fresh_clears",
    SUM(rp."sherpas") AS "sherpas",
    ROUND(AVG(rp."sherpas")) AS "average_sherpas",
    SUM(rp."total_time_played_seconds") AS "time_played_seconds",
    ROUND(AVG(rp."total_time_played_seconds")) AS "average_time_played_seconds",
    SUM(rp."wfr_score") AS "total_contest_score",
    3 * SUM(rp."wfr_score" * POWER(0.9, rp.rn - 3))::DOUBLE PRECISION / (POWER(1 + COUNT(rp."membership_id"), (1.0 / 3))) AS "weighted_contest_score"
FROM ranked_players rp
GROUP BY rp."group_id";

CREATE UNIQUE INDEX idx_clan_leaderboard_group_id ON "leaderboard"."clan_leaderboard" (group_id);
CREATE INDEX idx_clan_leaderboard_weighted_score ON "leaderboard"."clan_leaderboard" (weighted_contest_score DESC, group_id);
CREATE INDEX idx_clan_leaderboard_total_contest_score ON "leaderboard"."clan_leaderboard" (total_contest_score DESC, group_id);
CREATE INDEX idx_clan_leaderboard_total_sherpas ON "leaderboard"."clan_leaderboard" (sherpas DESC, group_id);
CREATE INDEX idx_clan_leaderboard_total_fresh_clears ON "leaderboard"."clan_leaderboard" (fresh_clears DESC, group_id);
CREATE INDEX idx_clan_leaderboard_total_clears ON "leaderboard"."clan_leaderboard" (clears DESC, group_id);
CREATE INDEX idx_clan_leaderboard_total_time ON "leaderboard"."clan_leaderboard" (time_played_seconds DESC, group_id);

-- =============================================================================
-- TEAM FIRST-CLEAR LEADERBOARD (per activity + version)
-- =============================================================================

DROP MATERIALIZED VIEW IF EXISTS "leaderboard"."team_activity_version_leaderboard";

CREATE MATERIALIZED VIEW "leaderboard"."team_activity_version_leaderboard" AS
WITH raw AS (
    SELECT
        av.activity_id,
        av.version_id,
        first_thousand.instance_id,
        first_thousand.time_after_launch AS value,
        ROW_NUMBER() OVER (PARTITION BY av.activity_id, av.version_id ORDER BY first_thousand.date_completed ASC, first_thousand.instance_id ASC) AS position,
        RANK() OVER (PARTITION BY av.activity_id, av.version_id ORDER BY first_thousand.date_completed ASC) AS rank
    FROM "definitions"."activity_version" av
    JOIN "definitions"."activity_definition" ad ON ad.id = av.activity_id AND ad.is_dungeon
    JOIN LATERAL (
        SELECT
            i.instance_id,
            i.date_completed,
            EXTRACT(EPOCH FROM (i.date_completed - COALESCE(av.release_date_override, ad.release_date))) AS time_after_launch
        FROM "core"."instance" i
        LEFT JOIN "flagging"."blacklist_instance" b USING ("instance_id")
        WHERE i.hash = av.hash
          AND i.completed
          AND i.player_count <= 3
          AND b.instance_id IS NULL
        ORDER BY i.date_completed ASC
        LIMIT 1000
    ) AS first_thousand ON true
)
SELECT raw.*, players.membership_ids
FROM raw
LEFT JOIN LATERAL (
    SELECT JSONB_AGG(fireteam.membership_id ORDER BY fireteam.membership_id) AS membership_ids
    FROM (
        SELECT ip.membership_id
        FROM "core"."instance_player" ip
        WHERE ip.instance_id = raw.instance_id
          AND ip.completed
        ORDER BY ip.membership_id
        LIMIT 3
    ) AS fireteam
) AS players ON true
WHERE raw.position <= 1000;

CREATE UNIQUE INDEX idx_team_activity_version_leaderboard_position ON "leaderboard"."team_activity_version_leaderboard" (activity_id ASC, version_id ASC, position ASC);
CREATE INDEX idx_team_activity_version_leaderboard_membership_id ON "leaderboard"."team_activity_version_leaderboard" USING GIN (membership_ids);

-- =============================================================================
-- INDIVIDUAL DUNGEON LEADERBOARD (per activity)
-- =============================================================================

DROP MATERIALIZED VIEW IF EXISTS "leaderboard"."individual_raid_leaderboard";

CREATE MATERIALIZED VIEW "leaderboard"."individual_dungeon_leaderboard" AS
WITH base AS (
  SELECT
    activity_id,
    membership_id,
    clears,
    fresh_clears,
    sherpas,
    total_time_played_seconds,
    total_count
  FROM "cache"."_individual_activity_leaderboard_cache"
  WHERE activity_id IN (
    SELECT id FROM "definitions"."activity_definition" WHERE is_dungeon
  )
),
ranked AS (
  SELECT
    activity_id,
    membership_id,
    clears,
    ROW_NUMBER() OVER (PARTITION BY activity_id ORDER BY clears DESC, membership_id ASC) AS clears_position,
    RANK() OVER (PARTITION BY activity_id ORDER BY clears DESC) AS clears_rank,
    fresh_clears,
    ROW_NUMBER() OVER (PARTITION BY activity_id ORDER BY fresh_clears DESC, membership_id ASC) AS fresh_clears_position,
    RANK() OVER (PARTITION BY activity_id ORDER BY fresh_clears DESC) AS fresh_clears_rank,
    sherpas,
    ROW_NUMBER() OVER (PARTITION BY activity_id ORDER BY sherpas DESC, membership_id ASC) AS sherpas_position,
    RANK() OVER (PARTITION BY activity_id ORDER BY sherpas DESC) AS sherpas_rank,
    total_time_played_seconds AS total_time_played,
    ROW_NUMBER() OVER (PARTITION BY activity_id ORDER BY total_time_played_seconds DESC, membership_id ASC) AS total_time_played_position,
    RANK() OVER (PARTITION BY activity_id ORDER BY total_time_played_seconds DESC) AS total_time_played_rank,
    NULLIF(total_count - 1, 0) AS count_minus_one
  FROM base
)
SELECT
  activity_id,
  membership_id,
  clears,
  clears_position,
  clears_rank,
  1.0 - ((clears_rank - 1)::numeric / count_minus_one) AS clears_percentile,
  fresh_clears,
  fresh_clears_position,
  fresh_clears_rank,
  1.0 - ((fresh_clears_rank - 1)::numeric / count_minus_one) AS fresh_clears_percentile,
  sherpas,
  sherpas_position,
  sherpas_rank,
  1.0 - ((sherpas_rank - 1)::numeric / count_minus_one) AS sherpas_percentile,
  total_time_played,
  total_time_played_position,
  total_time_played_rank,
  1.0 - ((total_time_played_rank - 1)::numeric / count_minus_one) AS total_time_played_percentile
FROM ranked;

CREATE UNIQUE INDEX idx_dungeon_leaderboard_activity_membership ON "leaderboard"."individual_dungeon_leaderboard" (activity_id ASC, membership_id ASC);
CREATE UNIQUE INDEX idx_dungeon_leaderboard_clears ON "leaderboard"."individual_dungeon_leaderboard" (activity_id ASC, clears_position ASC);
CREATE UNIQUE INDEX idx_dungeon_leaderboard_fresh_clears ON "leaderboard"."individual_dungeon_leaderboard" (activity_id ASC, fresh_clears_position ASC);
CREATE UNIQUE INDEX idx_dungeon_leaderboard_sherpas ON "leaderboard"."individual_dungeon_leaderboard" (activity_id ASC, sherpas_position ASC);
CREATE UNIQUE INDEX idx_dungeon_leaderboard_total_time_played ON "leaderboard"."individual_dungeon_leaderboard" (activity_id ASC, total_time_played_position ASC);

-- =============================================================================
-- CONTEST / DAY-ONE LEADERBOARD (D4)
-- =============================================================================
-- Ranks completions of each dungeon's launch-version hash (activity_version.is_world_first) inside the race
-- window: until contest_end where the dungeon had Contest Mode, otherwise until day_one_end (release + 24h).
-- Both start and completion must fall inside the window. Instances with more than 3 players are excluded (D3).

DROP MATERIALIZED VIEW IF EXISTS "leaderboard"."world_first_contest_leaderboard";

CREATE MATERIALIZED VIEW "leaderboard"."dungeon_contest_leaderboard" AS
WITH "entries" AS (
    SELECT
        av."activity_id",
        ROW_NUMBER() OVER (PARTITION BY av."activity_id" ORDER BY race."date_completed" ASC, race."instance_id" ASC) AS "position",
        RANK() OVER (PARTITION BY av."activity_id" ORDER BY race."date_completed" ASC) AS "rank",
        race."instance_id",
        race."date_completed",
        EXTRACT(EPOCH FROM (race."date_completed" - ad."release_date")) AS "time_after_launch",
        vd."is_challenge_mode"
    FROM "definitions"."activity_version" av
    JOIN "definitions"."activity_definition" ad ON ad."id" = av."activity_id" AND ad."is_dungeon"
    JOIN "definitions"."version_definition" vd ON vd."id" = av."version_id"
    JOIN LATERAL (
        SELECT i."instance_id", i."date_completed"
        FROM "core"."instance" i
        LEFT JOIN "flagging"."blacklist_instance" b USING ("instance_id")
        WHERE i."hash" = av."hash"
          AND i."completed"
          AND i."player_count" <= 3
          AND b."instance_id" IS NULL
          AND i."date_started" >= ad."release_date"
          AND i."date_started" < COALESCE(ad."contest_end", ad."day_one_end")
          AND i."date_completed" < COALESCE(ad."contest_end", ad."day_one_end")
        LIMIT 100000
    ) AS race ON true
    WHERE av."is_world_first"
)
SELECT "entries".*, "players"."membership_ids"
FROM "entries"
LEFT JOIN LATERAL (
    SELECT JSONB_AGG(fireteam."membership_id" ORDER BY fireteam."membership_id") AS "membership_ids"
    FROM (
        SELECT ip."membership_id"
        FROM "core"."instance_player" ip
        WHERE ip."instance_id" = "entries"."instance_id"
          AND ip."completed"
        ORDER BY ip."membership_id"
        LIMIT 3
    ) AS fireteam
) AS "players" ON true;

CREATE INDEX idx_dungeon_contest_leaderboard_rank ON "leaderboard"."dungeon_contest_leaderboard" (activity_id, position ASC);
CREATE UNIQUE INDEX idx_dungeon_contest_leaderboard_instance ON "leaderboard"."dungeon_contest_leaderboard" (instance_id);
CREATE INDEX idx_dungeon_contest_leaderboard_membership_ids ON "leaderboard"."dungeon_contest_leaderboard" USING GIN (membership_ids);
