#!/usr/bin/env bash
# Local disposable restore only, never a production restore command.
set -euo pipefail
umask 077
[[ $# = 1 && -f "$1" && ( "$1" == *.dump.age || "$1" == *.dump.cms ) ]] || { echo "Usage: restore-drill.sh /private/snapshot.dump.age|.cms" >&2;exit 2; }
snapshot="$1"
[[ -f "$snapshot.sha256" ]] || { echo "Missing backup checksum" >&2;exit 2; }
# Never obey paths contained in a supplied checksum manifest.
read -r expected _ <"$snapshot.sha256"
[[ "$expected" =~ ^[[:xdigit:]]{64}$ ]] || { echo "Invalid checksum" >&2;exit 2; }
if command -v sha256sum >/dev/null;then actual="$(sha256sum "$snapshot")";else actual="$(shasum -a 256 "$snapshot")";fi
[[ "${actual%% *}" == "$expected" ]] || { echo "Backup checksum mismatch" >&2;exit 1; }
case "$snapshot" in
 *.dump.age)
  : "${PACKDEE_RESTORE_AGE_IDENTITY:?Set local age identity file}"
  [[ -f "$PACKDEE_RESTORE_AGE_IDENTITY" ]] && command -v age >/dev/null || { echo "Missing local age identity or tool" >&2;exit 2; };;
 *.dump.cms)
  : "${PACKDEE_RESTORE_CMS_KEY:?Set local recovery private key}"
  : "${PACKDEE_RESTORE_CMS_CERT:?Set matching recovery certificate}"
  [[ -f "$PACKDEE_RESTORE_CMS_KEY" && -f "$PACKDEE_RESTORE_CMS_CERT" ]] && command -v openssl >/dev/null || { echo "Missing local CMS recovery key, certificate or openssl" >&2;exit 2; };;
esac
PG_BIN="${PG_BIN:-$(dirname "$(command -v initdb || true)")}"
if [[ ! -x "$PG_BIN/initdb" ]];then
 for candidate in /opt/homebrew/opt/postgresql@18/bin /opt/homebrew/opt/postgresql@17/bin /opt/homebrew/opt/postgresql@16/bin /usr/local/opt/postgresql@17/bin /usr/lib/postgresql/17/bin;do [[ -x "$candidate/initdb" ]] && { PG_BIN="$candidate";break; };done
fi
[[ -x "$PG_BIN/initdb" && -x "$PG_BIN/pg_restore" ]] || { echo "Compatible local PostgreSQL CLI required" >&2;exit 2; }
WORK="$(mktemp -d "${TMPDIR:-/tmp}/packdee-restore-drill.XXXXXX")"
RUNNING=0
cleanup(){ if [[ "$RUNNING" == 1 ]];then "$PG_BIN/pg_ctl" -D "$WORK/db" -m fast -w stop >/dev/null 2>&1||true;fi;rm -rf "$WORK"; }
trap cleanup EXIT
trap 'exit 130' INT TERM
# Do not inherit a real connection or service configuration.
unset PGHOST PGHOSTADDR PGPORT PGDATABASE PGUSER PGPASSWORD PGSERVICE PGSERVICEFILE PGOPTIONS PGAPPNAME
case "$snapshot" in
 *.dump.age) age -d -i "$PACKDEE_RESTORE_AGE_IDENTITY" -o "$WORK/snapshot.dump" "$snapshot";;
 *.dump.cms) openssl cms -decrypt -binary -inform DER -in "$snapshot" -recip "$PACKDEE_RESTORE_CMS_CERT" -inkey "$PACKDEE_RESTORE_CMS_KEY" -out "$WORK/snapshot.dump";;
esac
"$PG_BIN/pg_restore" -l "$WORK/snapshot.dump" >/dev/null
mkdir "$WORK/sock"
"$PG_BIN/initdb" -D "$WORK/db" -A trust -U "$(whoami)" >/dev/null
# A unique private socket directory, no TCP listener, explicit local port.
port=15439
"$PG_BIN/pg_ctl" -D "$WORK/db" -l "$WORK/postgres.log" -o "-k $WORK/sock -h '' -p $port" -w start >/dev/null
RUNNING=1
"$PG_BIN/createdb" -h "$WORK/sock" -p "$port" -U "$(whoami)" restore_drill
"$PG_BIN/pg_restore" --no-owner --no-acl --exit-on-error -h "$WORK/sock" -p "$port" -U "$(whoami)" -d restore_drill "$WORK/snapshot.dump"
psql=("$PG_BIN/psql" -h "$WORK/sock" -p "$port" -U "$(whoami)" -d restore_drill -v ON_ERROR_STOP=1 -At)
tables="$("${psql[@]}" -c "SELECT count(*) FROM information_schema.tables WHERE table_schema='public';")"
[[ "$tables" =~ ^[0-9]+$ && "$tables" -gt 0 ]] || { echo "Restored archive contains no public tables" >&2;exit 1; }
echo "public_tables=$tables"
# Count known business records without printing customer data. The operator
# compares to the source manifest; empty/missing tables are not a verified count.
for t in order_models order_item_models warehouse_stock_models stock_movements meta_comment_models chat_message_models membership_models;do
 if [[ "$("${psql[@]}" -c "SELECT to_regclass('public.$t') IS NOT NULL;")" == t ]];then
  echo "$t=$("${psql[@]}" -c "SELECT count(*) FROM public.$t;")"
 else
  echo "$t=not_present"
 fi
done
echo "PASS isolated restore drill (compare business counts to the source manifest)"
