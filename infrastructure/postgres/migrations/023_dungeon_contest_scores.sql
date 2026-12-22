-- Dungeon Contest / Day-One score (CLAUDE.md D4: core.player.wfr_score is repurposed as this score).
--
-- Adapted from RaidHub's update_wfr_scores() (integrations/postgres/wf_score_updater.sql, removed in RaidHub's
-- V2). For each dungeon race in leaderboard.dungeon_contest_leaderboard (completions during contest mode, or
-- during day one when the dungeon had no contest mode; at most 3 players, no blacklisted runs), a player scores
-- 1/sqrt(rank) for their best finish, weighted by 1.25^(activity_id - 1) so newer dungeons count for more
-- (activity ids follow release order). wfr_score is the sum over dungeons; everyone else gets 0.
--
-- refresh-view runs this right after refreshing dungeon_contest_leaderboard.
CREATE OR REPLACE FUNCTION "leaderboard"."update_dungeon_contest_scores"()
RETURNS INTEGER AS $$
DECLARE
    updated_count INTEGER;
BEGIN
    WITH entries AS (
        SELECT c.activity_id, c.rank, jsonb_array_elements_text(c.membership_ids)::bigint AS membership_id
        FROM "leaderboard"."dungeon_contest_leaderboard" c
        WHERE c.membership_ids IS NOT NULL
    ), best AS (
        SELECT DISTINCT ON (membership_id, activity_id)
            membership_id,
            (1 / SQRT(rank)) * POWER(1.25, activity_id - 1) AS score
        FROM entries
        ORDER BY membership_id, activity_id, rank ASC
    ), totals AS (
        SELECT membership_id, SUM(score)::double precision AS score
        FROM best
        GROUP BY membership_id
    ), target AS (
        -- every player with a score, plus everyone whose old score must go back to 0
        SELECT p.membership_id, COALESCE(t.score, 0) AS score
        FROM "core"."player" p
        LEFT JOIN totals t ON t.membership_id = p.membership_id
        WHERE t.membership_id IS NOT NULL OR p.wfr_score <> 0
    )
    UPDATE "core"."player" p
    SET wfr_score = target.score
    FROM target
    WHERE p.membership_id = target.membership_id
        AND p.wfr_score IS DISTINCT FROM target.score;

    GET DIAGNOSTICS updated_count = ROW_COUNT;
    RETURN updated_count;
END;
$$ LANGUAGE plpgsql;
