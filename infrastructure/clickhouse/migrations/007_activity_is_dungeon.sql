-- DungeonHub: re-create the PostgreSQL-engine activity table so it exposes is_dungeon (Postgres migration 013).
-- The engine table only stores a column mapping, so dropping it loses no data.
-- is_raid stays mapped until Postgres drops it. Columns that are NULL for dungeons are Nullable here.

DROP TABLE IF EXISTS activity;

CREATE TABLE activity
(
    id Int32,
    name String,
    is_sunset UInt8,
    is_raid UInt8,
    is_dungeon UInt8,
    path String,
    release_date DateTime,
    contest_end Nullable(DateTime),
    week_one_end Nullable(DateTime),
    milestone_hash Nullable(UInt32),
    day_one_end DateTime
)
ENGINE = PostgreSQL(postgres_creds, database='raidhub', schema='definitions', table='activity_definition');
