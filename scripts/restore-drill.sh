#!/usr/bin/env bash
# Local disposable restore only, never a production restore command.
set -euo pipefail
umask 077
[[ $# = 1 && "$1" == *.dump.age && -f "$1" ]] || { echo "Usage: restore-drill.sh /private/snapshot.dump.age" >&2;exit 2; }
: "${PACKDEE_RESTORE_AGE_IDENTITY:?Set local age identity file}"
[[ -f "$PACKDEE_RESTORE_AGE_IDENTITY" ]] || { echo "Missing local identity" >&2;exit 2; }
PG_BIN="${PG_BIN:-$(dirname "$(command -v initdb || true)")}"
if [[ ! -x "$PG_BIN/initdb" ]];then
 for candidate in /opt/homebrew/opt/postgresql@17/bin /usr/local/opt/postgresql@17/bin /usr/lib/postgresql/17/bin;do [[ -x "$candidate/initdb" ]] && { PG_BIN="$candidate";break; };done
fi
[[ -x "$PG_BIN/initdb" && -x "$PG_BIN/pg_restore" ]] || { echo "PostgreSQL 17 CLI required" >&2;exit 2; }
WORK="$(mktemp -d "${TMPDIR:-/tmp}/packdee-restore-drill.XXXXXX")"
RUNNING=0
cleanup(){ if [[ "$RUNNING" == 1 ]];then "$PG_BIN/pg_ctl" -D "$WORK/db" -m fast -w stop >/dev/null 2>&1||true;fi;rm -rf "$WORK"; }
trap cleanup EXIT
# Only private temp storage, no network listener, no production credentials.
age -d -i "$PACKDEE_RESTORE_AGE_IDENTITY" -o "$WORK/snapshot.dump" "$1"
"$PG_BIN/pg_restore" -l "$WORK/snapshot.dump" >/dev/null
mkdir "$WORK/sock"
"$PG_BIN/initdb" -D "$WORK/db" -A trust -U "$(whoami)" >/dev/null
"$PG_BIN/pg_ctl" -D "$WORK/db" -l "$WORK/postgres.log" -o "-k $WORK/sock -h ''" -w start >/dev/null
RUNNING=1
"$PG_BIN/createdb" -h "$WORK/sock" -U "$(whoami)" restore_drill
"$PG_BIN/pg_restore" --no-owner --no-acl --exit-on-error -h "$WORK/sock" -U "$(whoami)" -d restore_drill "$WORK/snapshot.dump"
"$PG_BIN/psql" -h "$WORK/sock" -U "$(whoami)" -d restore_drill -v ON_ERROR_STOP=1 -Atc "SELECT count(*) FROM information_schema.tables WHERE table_schema='public';"
echo "PASS isolated restore drill (does not verify business-record counts)"
