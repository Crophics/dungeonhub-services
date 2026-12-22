#!/usr/bin/env bash
# Runs the committed schedule in the real cron image, with every job due each minute, and checks that jobs crond
# starts reach the databases. Needs .env, a migrated and seeded Postgres, and RabbitMQ from docker-compose.yml.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/../.."

log=volumes/cron/log/raidhub/cron.log
schedule=volumes/cron/smoke-test.crontab
mkdir -p volumes/cron
sed -E '/run-job (refresh-view|cheat-detection)/!d; s/^([^ ]+ ){5}/* * * * * /' \
    infrastructure/cron/jobs.crontab > "$schedule"

compose=(env CRON_JOBS_FILE="./$schedule" docker compose --env-file ./.env)
trap '"${compose[@]}" rm -sf cron > /dev/null 2>&1' EXIT

"${compose[@]}" build cron
"${compose[@]}" up -d --no-deps --force-recreate cron
started=$(date -u +%Y-%m-%dT%H:%M)

expected=(
    'VIEW_REFRESHED.*view=individual_global_leaderboard'
    'VIEW_REFRESHED.*view=individual_dungeon_leaderboard'
    'VIEW_REFRESHED.*view=dungeon_contest_leaderboard'
    'VIEW_REFRESHED.*view=team_activity_version_leaderboard'
    '\[cheat-detection\].*PROCESSING_COMPLETE'
)

missing=("${expected[@]}")
for _ in $(seq 1 30); do
    sleep 5
    missing=()
    for pattern in "${expected[@]}"; do
        awk -v s="$started" '$0 >= s' "$log" 2> /dev/null | grep -q "$pattern" || missing+=("$pattern")
    done
    if [ "${#missing[@]}" -eq 0 ]; then
        echo "All scheduled jobs reached the databases"
        exit 0
    fi
done

echo "Scheduled jobs that did not finish:"
printf '  %s\n' "${missing[@]}"
"${compose[@]}" logs --tail=200 cron
exit 1
