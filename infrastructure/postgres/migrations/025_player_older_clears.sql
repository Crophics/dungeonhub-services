-- Dungeon clears from before the history cutoff (Season of the Haunted, 2022-05-24). Those runs are not stored,
-- because Bungie did not reliably report full clears then. Only how many the player finished per dungeon is kept,
-- to show next to the totals. They never count toward totals or leaderboards. Read once per opened profile, since
-- the old history no longer changes.
CREATE TABLE IF NOT EXISTS "core"."player_older_clears" (
    "membership_id" BIGINT PRIMARY KEY,
    -- {"<activity_id>": clears}, {} when there are none
    "clears" JSONB NOT NULL,
    "read_at" TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

GRANT SELECT ON "core"."player_older_clears" TO "readonly";
