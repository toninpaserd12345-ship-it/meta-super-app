#!/usr/bin/env bash
# Run explicitly on the authorized Packdee server. Never invoked by deploy.
# Requires age recipient and a private local backup directory; no password output.
set -euo pipefail
umask 077
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
: "${PACKDEE_BACKUP_DIR:?Set private backup directory}"
: "${PACKDEE_BACKUP_AGE_RECIPIENT:?Set age public recipient}"
[[ "$PACKDEE_BACKUP_DIR" = /* ]] || { echo "Use an absolute backup path" >&2; exit 2; }
command -v age >/dev/null || { echo "age is required" >&2; exit 2; }
mkdir -p "$PACKDEE_BACKUP_DIR"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
FINAL="$PACKDEE_BACKUP_DIR/packdee-postgres-$STAMP.dump.age"
TMP="$(mktemp "$PACKDEE_BACKUP_DIR/.packdee-XXXXXX")"
trap 'rm -f "$TMP"' EXIT
# pg_dump returns a consistent snapshot; pipefail prevents publishing partial dumps.
docker compose -p meta-super-app -f docker-compose.prod.yml exec -T postgres pg_dump -U postgres -d meta_super_app -Fc --no-owner --no-acl | age -r "$PACKDEE_BACKUP_AGE_RECIPIENT" -o "$TMP"
[[ -s "$TMP" ]] || { echo "Empty encrypted backup" >&2; exit 1; }
# Atomic no-overwrite publish; a concurrent same-second backup must fail, not report an old file.
ln "$TMP" "$FINAL" || { echo "Backup destination already exists" >&2; exit 1; }
rm -f "$TMP"
if command -v sha256sum >/dev/null; then (cd "$PACKDEE_BACKUP_DIR";sha256sum "$(basename "$FINAL")" >"$(basename "$FINAL").sha256");else (cd "$PACKDEE_BACKUP_DIR";shasum -a 256 "$(basename "$FINAL")" >"$(basename "$FINAL").sha256");fi
echo "Encrypted core database backup created: $(basename "$FINAL")"
echo "Scope: meta_super_app only. If CHAT_DATABASE_URL is separate, back it up and verify its restore independently."
# Optional authorized existing rclone remote. Never upload plaintext.
if [[ -n "${PACKDEE_BACKUP_REMOTE:-}" ]];then
 command -v rclone >/dev/null
 rclone copyto "$FINAL" "${PACKDEE_BACKUP_REMOTE%/}/$(basename "$FINAL")" --immutable
 rclone copyto "$FINAL.sha256" "${PACKDEE_BACKUP_REMOTE%/}/$(basename "$FINAL").sha256" --immutable
fi
