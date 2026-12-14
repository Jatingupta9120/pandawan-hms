#!/bin/sh
# Daily backup (cron: 0 3 * * * /opt/pandawan-hms/deploy/backup.sh). Keeps 14 days.
set -e
cd "$(dirname "$0")"
mkdir -p backups
docker compose exec -T api sh -c 'cd /data && tar -cz pandawan.db* kyc' > "backups/pandawan-$(date +%F).tar.gz"
find backups -name 'pandawan-*.tar.gz' -mtime +14 -delete
