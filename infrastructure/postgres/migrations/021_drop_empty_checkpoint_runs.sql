-- Empty checkpoint runs and In Dungeon Time eligibility.
--
-- core.dropped_instance lists runs that were fetched but deliberately not stored: checkpoint runs (fresh false)
-- that nobody completed, such as checkpoint lobbies and checkpoint grabs. instance.CheckExists reads it so the
-- PGCR crawl does not fetch them again.
CREATE TABLE "core"."dropped_instance" (
    "instance_id" BIGINT NOT NULL PRIMARY KEY,
    "reason" TEXT NOT NULL,
    "dropped_at" TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- In Dungeon Time leaves out accounts that complete under 5% of their runs, and recorded checkpoint bots
-- (flagging.checkpoint_bot, which complete 20-40% of their runs because real fireteams finish from their
-- checkpoints). Those accounts are not cheaters: cheat_level is untouched and they stay on every other board.
CREATE MATERIALIZED VIEW "cache"."_in_dungeon_time_eligibility" AS
SELECT p."membership_id"
FROM "core"."player" p
WHERE p."clears" > 0
    AND NOT p."is_private"
    AND NOT EXISTS (SELECT 1 FROM "flagging"."checkpoint_bot" b WHERE b."membership_id" = p."membership_id")
    AND p."clears" * 20 >= (SELECT COUNT(*) FROM "core"."instance_player" ip WHERE ip."membership_id" = p."membership_id");

CREATE UNIQUE INDEX idx_in_dungeon_time_eligibility_membership_id ON "cache"."_in_dungeon_time_eligibility" (membership_id);

-- The leaderboard caches give ineligible accounts zero time, which ranks them last for In Dungeon Time only.
-- Recreating them drops the two leaderboards built on them; those are recreated unchanged below.
DROP MATERIALIZED VIEW "cache"."_global_leaderboard_cache" CASCADE;
DROP MATERIALIZED VIEW "cache"."_individual_activity_leaderboard_cache" CASCADE;

CREATE MATERIALIZED VIEW "cache"."_global_leaderboard_cache" AS
SELECT
    p."membership_id",
    p."clears",
    p."fresh_clears",
    p."sherpas",
    p."sum_of_best",
    CASE WHEN e."membership_id" IS NOT NULL THEN p."total_time_played_seconds" ELSE 0 END AS "total_time_played_seconds",
    p."wfr_score",
    COUNT(*) OVER ()::numeric AS "total_count"
FROM "core"."player" p
LEFT JOIN "cache"."_in_dungeon_time_eligibility" e ON e."membership_id" = p."membership_id"
WHERE p."clears" > 0 AND NOT p."is_private" AND p."cheat_level" < 2;

CREATE UNIQUE INDEX idx_global_leaderboard_cache_membership_id ON "cache"."_global_leaderboard_cache" (membership_id ASC);

CREATE MATERIALIZED VIEW "cache"."_individual_activity_leaderboard_cache" AS
SELECT
    ps."activity_id",
    ps."membership_id",
    ps."clears",
    ps."fresh_clears",
    ps."sherpas",
    CASE WHEN e."membership_id" IS NOT NULL THEN ps."total_time_played_seconds" ELSE 0 END AS "total_time_played_seconds",
    COUNT(*) OVER (PARTITION BY ps."activity_id") AS "total_count"
FROM "core"."player_stats" ps
JOIN "core"."player" p ON p."membership_id" = ps."membership_id"
LEFT JOIN "cache"."_in_dungeon_time_eligibility" e ON e."membership_id" = ps."membership_id"
WHERE ps."clears" > 0 AND NOT p."is_private" AND p."cheat_level" < 2;

CREATE UNIQUE INDEX idx_individual_activity_leaderboard_cache_activity_membership ON "cache"."_individual_activity_leaderboard_cache" (activity_id ASC, membership_id ASC);

-- Unchanged definitions (from the live database, as created by migrations 006 and 016)
CREATE MATERIALIZED VIEW leaderboard.individual_global_leaderboard AS
WITH base AS (
         SELECT _global_leaderboard_cache.membership_id,
            _global_leaderboard_cache.clears,
            _global_leaderboard_cache.fresh_clears,
            _global_leaderboard_cache.sherpas,
            _global_leaderboard_cache.sum_of_best,
            _global_leaderboard_cache.total_time_played_seconds,
            _global_leaderboard_cache.wfr_score,
            _global_leaderboard_cache.total_count
           FROM _global_leaderboard_cache
        ), total_count AS (
         SELECT DISTINCT base_1.total_count AS cnt
           FROM base base_1
         LIMIT 1
        ), clears_ranked AS (
         SELECT base_1.membership_id,
            base_1.clears,
            row_number() OVER (ORDER BY base_1.clears DESC, base_1.membership_id) AS clears_position,
            rank() OVER (ORDER BY base_1.clears DESC) AS clears_rank,
            (1.0 - (((rank() OVER (ORDER BY base_1.clears DESC) - 1))::numeric / (tc.cnt - (1)::numeric))) AS clears_percentile
           FROM base base_1,
            total_count tc
        ), fresh_clears_ranked AS (
         SELECT base_1.membership_id,
            base_1.fresh_clears,
            row_number() OVER (ORDER BY base_1.fresh_clears DESC, base_1.membership_id) AS fresh_clears_position,
            rank() OVER (ORDER BY base_1.fresh_clears DESC) AS fresh_clears_rank,
            (1.0 - (((rank() OVER (ORDER BY base_1.fresh_clears DESC) - 1))::numeric / (tc.cnt - (1)::numeric))) AS fresh_clears_percentile
           FROM base base_1,
            total_count tc
        ), sherpas_ranked AS (
         SELECT base_1.membership_id,
            base_1.sherpas,
            row_number() OVER (ORDER BY base_1.sherpas DESC, base_1.membership_id) AS sherpas_position,
            rank() OVER (ORDER BY base_1.sherpas DESC) AS sherpas_rank,
            (1.0 - (((rank() OVER (ORDER BY base_1.sherpas DESC) - 1))::numeric / (tc.cnt - (1)::numeric))) AS sherpas_percentile
           FROM base base_1,
            total_count tc
        ), speed_ranked AS (
         SELECT base_1.membership_id,
            base_1.sum_of_best AS speed,
            row_number() OVER (ORDER BY base_1.sum_of_best, base_1.membership_id) AS speed_position,
            rank() OVER (ORDER BY base_1.sum_of_best) AS speed_rank,
            (1.0 - (((rank() OVER (ORDER BY base_1.sum_of_best) - 1))::numeric / (tc.cnt - (1)::numeric))) AS speed_percentile
           FROM base base_1,
            total_count tc
        ), total_time_played_ranked AS (
         SELECT base_1.membership_id,
            base_1.total_time_played_seconds AS total_time_played,
            row_number() OVER (ORDER BY base_1.total_time_played_seconds DESC, base_1.membership_id) AS total_time_played_position,
            rank() OVER (ORDER BY base_1.total_time_played_seconds DESC) AS total_time_played_rank,
            (1.0 - (((rank() OVER (ORDER BY base_1.total_time_played_seconds DESC) - 1))::numeric / (tc.cnt - (1)::numeric))) AS total_time_played_percentile
           FROM base base_1,
            total_count tc
        ), wfr_score_ranked AS (
         SELECT base_1.membership_id,
            base_1.wfr_score,
            row_number() OVER (ORDER BY base_1.wfr_score DESC, base_1.membership_id) AS wfr_score_position,
            rank() OVER (ORDER BY base_1.wfr_score DESC) AS wfr_score_rank,
            (1.0 - (((rank() OVER (ORDER BY base_1.wfr_score DESC) - 1))::numeric / (tc.cnt - (1)::numeric))) AS wfr_score_percentile
           FROM base base_1,
            total_count tc
        )
 SELECT base.membership_id,
    clears_ranked.clears,
    clears_ranked.clears_position,
    clears_ranked.clears_rank,
    clears_ranked.clears_percentile,
    fresh_clears_ranked.fresh_clears,
    fresh_clears_ranked.fresh_clears_position,
    fresh_clears_ranked.fresh_clears_rank,
    fresh_clears_ranked.fresh_clears_percentile,
    sherpas_ranked.sherpas,
    sherpas_ranked.sherpas_position,
    sherpas_ranked.sherpas_rank,
    sherpas_ranked.sherpas_percentile,
    speed_ranked.speed,
    speed_ranked.speed_position,
    speed_ranked.speed_rank,
    speed_ranked.speed_percentile,
    total_time_played_ranked.total_time_played,
    total_time_played_ranked.total_time_played_position,
    total_time_played_ranked.total_time_played_rank,
    total_time_played_ranked.total_time_played_percentile,
    wfr_score_ranked.wfr_score,
    wfr_score_ranked.wfr_score_position,
    wfr_score_ranked.wfr_score_rank,
    wfr_score_ranked.wfr_score_percentile
   FROM ((((((base
     JOIN clears_ranked ON ((base.membership_id = clears_ranked.membership_id)))
     JOIN fresh_clears_ranked ON ((base.membership_id = fresh_clears_ranked.membership_id)))
     JOIN sherpas_ranked ON ((base.membership_id = sherpas_ranked.membership_id)))
     JOIN speed_ranked ON ((base.membership_id = speed_ranked.membership_id)))
     JOIN total_time_played_ranked ON ((base.membership_id = total_time_played_ranked.membership_id)))
     JOIN wfr_score_ranked ON ((base.membership_id = wfr_score_ranked.membership_id)));

CREATE UNIQUE INDEX idx_global_leaderboard_clears ON leaderboard.individual_global_leaderboard USING btree (clears_position);
CREATE UNIQUE INDEX idx_global_leaderboard_fresh_clears ON leaderboard.individual_global_leaderboard USING btree (fresh_clears_position);
CREATE UNIQUE INDEX idx_global_leaderboard_membership_id ON leaderboard.individual_global_leaderboard USING btree (membership_id);
CREATE UNIQUE INDEX idx_global_leaderboard_sherpas ON leaderboard.individual_global_leaderboard USING btree (sherpas_position);
CREATE UNIQUE INDEX idx_global_leaderboard_speed ON leaderboard.individual_global_leaderboard USING btree (speed_position);
CREATE UNIQUE INDEX idx_global_leaderboard_total_time_played ON leaderboard.individual_global_leaderboard USING btree (total_time_played_position);
CREATE UNIQUE INDEX idx_global_leaderboard_wfr_score ON leaderboard.individual_global_leaderboard USING btree (wfr_score_position);

CREATE MATERIALIZED VIEW leaderboard.individual_dungeon_leaderboard AS
WITH base AS (
         SELECT _individual_activity_leaderboard_cache.activity_id,
            _individual_activity_leaderboard_cache.membership_id,
            _individual_activity_leaderboard_cache.clears,
            _individual_activity_leaderboard_cache.fresh_clears,
            _individual_activity_leaderboard_cache.sherpas,
            _individual_activity_leaderboard_cache.total_time_played_seconds,
            _individual_activity_leaderboard_cache.total_count
           FROM _individual_activity_leaderboard_cache
          WHERE (_individual_activity_leaderboard_cache.activity_id IN ( SELECT activity_definition.id
                   FROM activity_definition
                  WHERE activity_definition.is_dungeon))
        ), ranked AS (
         SELECT base.activity_id,
            base.membership_id,
            base.clears,
            row_number() OVER (PARTITION BY base.activity_id ORDER BY base.clears DESC, base.membership_id) AS clears_position,
            rank() OVER (PARTITION BY base.activity_id ORDER BY base.clears DESC) AS clears_rank,
            base.fresh_clears,
            row_number() OVER (PARTITION BY base.activity_id ORDER BY base.fresh_clears DESC, base.membership_id) AS fresh_clears_position,
            rank() OVER (PARTITION BY base.activity_id ORDER BY base.fresh_clears DESC) AS fresh_clears_rank,
            base.sherpas,
            row_number() OVER (PARTITION BY base.activity_id ORDER BY base.sherpas DESC, base.membership_id) AS sherpas_position,
            rank() OVER (PARTITION BY base.activity_id ORDER BY base.sherpas DESC) AS sherpas_rank,
            base.total_time_played_seconds AS total_time_played,
            row_number() OVER (PARTITION BY base.activity_id ORDER BY base.total_time_played_seconds DESC, base.membership_id) AS total_time_played_position,
            rank() OVER (PARTITION BY base.activity_id ORDER BY base.total_time_played_seconds DESC) AS total_time_played_rank,
            NULLIF((base.total_count - 1), 0) AS count_minus_one
           FROM base
        )
 SELECT ranked.activity_id,
    ranked.membership_id,
    ranked.clears,
    ranked.clears_position,
    ranked.clears_rank,
    (1.0 - (((ranked.clears_rank - 1))::numeric / (ranked.count_minus_one)::numeric)) AS clears_percentile,
    ranked.fresh_clears,
    ranked.fresh_clears_position,
    ranked.fresh_clears_rank,
    (1.0 - (((ranked.fresh_clears_rank - 1))::numeric / (ranked.count_minus_one)::numeric)) AS fresh_clears_percentile,
    ranked.sherpas,
    ranked.sherpas_position,
    ranked.sherpas_rank,
    (1.0 - (((ranked.sherpas_rank - 1))::numeric / (ranked.count_minus_one)::numeric)) AS sherpas_percentile,
    ranked.total_time_played,
    ranked.total_time_played_position,
    ranked.total_time_played_rank,
    (1.0 - (((ranked.total_time_played_rank - 1))::numeric / (ranked.count_minus_one)::numeric)) AS total_time_played_percentile
   FROM ranked;

CREATE UNIQUE INDEX idx_dungeon_leaderboard_activity_membership ON leaderboard.individual_dungeon_leaderboard USING btree (activity_id, membership_id);
CREATE UNIQUE INDEX idx_dungeon_leaderboard_clears ON leaderboard.individual_dungeon_leaderboard USING btree (activity_id, clears_position);
CREATE UNIQUE INDEX idx_dungeon_leaderboard_fresh_clears ON leaderboard.individual_dungeon_leaderboard USING btree (activity_id, fresh_clears_position);
CREATE UNIQUE INDEX idx_dungeon_leaderboard_sherpas ON leaderboard.individual_dungeon_leaderboard USING btree (activity_id, sherpas_position);
CREATE UNIQUE INDEX idx_dungeon_leaderboard_total_time_played ON leaderboard.individual_dungeon_leaderboard USING btree (activity_id, total_time_played_position);
