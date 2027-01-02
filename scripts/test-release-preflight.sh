#!/usr/bin/env bash
# Tests the actual workflow functions against a private disposable PG cluster.
# No Docker daemon, remote credentials, production database, or deployment.
set -euo pipefail
umask 077
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/packdee-preflight-test.XXXXXX")"
PG="${PG_BIN:-}"
if [[ -z "$PG" ]];then
 for candidate in /opt/homebrew/opt/postgresql@18/bin /opt/homebrew/opt/postgresql@17/bin /opt/homebrew/opt/postgresql@16/bin /usr/lib/postgresql/18/bin /usr/lib/postgresql/17/bin /usr/lib/postgresql/16/bin;do
  if [[ -x "$candidate/initdb" ]];then PG="$candidate";break;fi
 done
fi
[[ -x "$PG/initdb" ]] || { echo 'Local PostgreSQL CLI required' >&2;exit 2; }
RUNNING=0
cleanup(){ if [[ "$RUNNING" == 1 ]];then "$PG/pg_ctl" -D "$WORK/db" -m fast -w stop >/dev/null 2>&1||true;fi;rm -rf -- "$WORK"; }
trap cleanup EXIT
trap 'exit 130' INT TERM
unset PGHOST PGHOSTADDR PGPORT PGDATABASE PGUSER PGPASSWORD PGSERVICE PGSERVICEFILE PGOPTIONS PGAPPNAME
export PATH="$PG:$PATH"
python3 - "$ROOT" "$WORK" <<'PY'
from pathlib import Path
import sys
root,work=map(Path,sys.argv[1:])
def extract(file,start,end):
 s=(root/'.github/workflows'/file).read_text().split('          script: |\n',1)[1]
 s='\n'.join(line[12:] for line in s.splitlines())
 return s[s.index(start):s.index(end)]
(work/'functions.sh').write_text(extract('release-preflight.yml','read_db_config() {','scope=$(read_db_config scope)')+extract('release-preflight.yml','backup_store() {','core_file=$(backup_store core)')+extract('backend-ci-cd.yml','verify_release_preflight() {','if ! verify_release_preflight; then'))
PY
bash -n "$WORK/functions.sh"
source "$WORK/functions.sh"
mkdir "$WORK/socket"
"$PG/initdb" -D "$WORK/db" -A trust -U "$(whoami)" >/dev/null
port=15442
"$PG/pg_ctl" -D "$WORK/db" -l "$WORK/postgres.log" -o "-h '' -k $WORK/socket -p $port" -w start >/dev/null
RUNNING=1
for database in core_fixture chat_fixture core_restored chat_restored;do
 "$PG/createdb" -h "$WORK/socket" -p "$port" "$database"
done
psql_db(){ "$PG/psql" -h "$WORK/socket" -p "$port" -d "$1" -v ON_ERROR_STOP=1 -Atc "$2"; }
psql_db core_fixture "CREATE TABLE qa_order(value integer);INSERT INTO qa_order VALUES(110000);" >/dev/null
psql_db chat_fixture "CREATE TABLE qa_chat(value text);INSERT INTO qa_chat VALUES('synthetic message');" >/dev/null
core_dsn="host=$WORK/socket port=$port dbname=core_fixture user=$(whoami) sslmode=disable"
chat_dsn="host=$WORK/socket port=$port dbname=chat_fixture user=$(whoami) sslmode=disable"
config_json(){ python3 - "$core_dsn" "$1" <<'PY'
import json,sys
print(json.dumps(['DATABASE_URL='+sys.argv[1], 'CHAT_DATABASE_URL='+sys.argv[2], 'UNRELATED_SECRET=never-output']))
PY
}
CONFIG=$(config_json "$chat_dsn")
release_sha=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
cid=synthetic-container
old_cid="$cid"
old_image="sha256:$(printf '%064d' 1)"
image_override="$old_image"
# Stubs intercept all Docker/Compose interactions; only the isolated pg_dump is real.
docker(){
 if [[ "$1" == inspect && "$2" == -f && "$3" == '{{json .Config.Env}}' && "$4" == "$cid" ]];then printf '%s\n' "$CONFIG"
 elif [[ "$1" == inspect && "$2" == -f && "$3" == '{{.State.Running}}' && "$4" == "$cid" ]];then echo true
 elif [[ "$1" == image && "$2" == inspect && "$3" == -f && "$4" == '{{.Id}}' ]];then printf '%s\n' "$image_override"
 else echo 'Unexpected Docker call' >&2;return 1;fi
}
compose(){
 if [[ "$*" == "ps -q api" ]];then printf '%s\n' "$cid"
 elif [[ "$1 $2 $3 $4" == 'exec -T postgres sh' ]];then shift 3; "$@"
 else echo 'Unexpected Compose call' >&2;return 1;fi
}
export HOME="$WORK/home"
dir="$HOME/packdee-release-backups";mkdir -p "$dir"
cert="$WORK/test.crt";key="$WORK/test.key"
openssl req -x509 -newkey rsa:2048 -nodes -subj /CN=Packdee-isolated-QA -days 1 -keyout "$key" -out "$cert" >/dev/null 2>&1
stamp=20270102T073000Z
[[ "$(read_db_config scope)" == split ]]
core_file=$(backup_store core);chat_file=$(backup_store chat)
hash_file(){ local value;value=$(sha256sum "$dir/$1"); printf '%s' "${value%% *}"; }
core_hash=$(hash_file "$core_file");chat_hash=$(hash_file "$chat_file")
manifest="$dir/release-$release_sha.preflight"
write_manifest(){ printf '%s\n' "$release_sha" "$old_cid" "$old_image" "$1" "$2" "$3" "$4" "$5" "$6" > "$manifest"; }
now=$(date +%s)
write_manifest "$now" split "$core_file" "$core_hash" "$chat_file" "$chat_hash"
verify_release_preflight
for kind in core chat;do
 if [[ "$kind" == core ]];then file="$core_file";else file="$chat_file";fi
 openssl cms -decrypt -binary -inform DER -in "$dir/$file" -recip "$cert" -inkey "$key" -out "$WORK/$kind.dump"
 "$PG/pg_restore" -h "$WORK/socket" -p "$port" -d "${kind}_restored" --no-owner --no-acl --exit-on-error "$WORK/$kind.dump"
done
[[ "$(psql_db core_restored 'SELECT value FROM qa_order')" == 110000 ]]
[[ "$(psql_db chat_restored 'SELECT value FROM qa_chat')" == 'synthetic message' ]]
echo 'PASS split configured database backups, decrypt and restore exact values'
reject(){ if verify_release_preflight >/dev/null 2>&1;then echo "FAIL accepted $1" >&2;exit 1;else echo "PASS rejected $1";fi; }
write_manifest "$((now-1801))" split "$core_file" "$core_hash" "$chat_file" "$chat_hash";reject stale
write_manifest "$((now+60))" split "$core_file" "$core_hash" "$chat_file" "$chat_hash";reject future
write_manifest "$now" split "$core_file" "$core_hash" - -;reject missing-chat
write_manifest "$now" split "../$core_file" "$core_hash" "$chat_file" "$chat_hash";reject traversal
write_manifest "$now" split "$core_file" "$core_hash" "$chat_file" "$chat_hash"
old_cid=other-container;reject different-container;old_cid="$cid"
right_sha="$release_sha"; release_sha=bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb;reject different-sha;release_sha="$right_sha"
image_override=sha256:other;reject different-image;image_override="$old_image"
cp "$dir/$chat_file" "$WORK/chat-original"
printf tamper >> "$dir/$chat_file";reject tampered-chat
mv "$WORK/chat-original" "$dir/$chat_file"
verify_release_preflight
CONFIG=$(config_json "$core_dsn")
reject scope-changed
write_manifest "$now" shared "$core_file" "$core_hash" - -
verify_release_preflight
echo 'PASS shared source requires one verified archive'
CONFIG='["CHAT_DATABASE_URL=missing-core"]';reject missing-core-config
CONFIG='["DATABASE_URL=one","DATABASE_URL=two"]';reject duplicate-config
CONFIG=$(config_json "$core_dsn")
mv "$manifest" "$WORK/manifest";reject missing-manifest
mv "$WORK/manifest" "$manifest"
echo 'PASS exact candidate guard without deploying'
