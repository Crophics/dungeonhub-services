#!/bin/sh
# dcron ignores a crontab that root does not own, and a bind-mounted file keeps its owner from the host. Install a
# root-owned copy before crond and the cron manager start.
set -e

install -d /var/spool/cron/crontabs
install -o root -g root -m 600 /etc/raidhub/jobs.crontab /var/spool/cron/crontabs/root

exec "$@"
