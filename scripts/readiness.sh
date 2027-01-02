#!/usr/bin/env bash
# Repeatable release gate, using only newly-created localhost fixtures.
# Usage: bash scripts/readiness.sh [quick|full]
# Successful disposable outputs are removed by default. PACKDEE_KEEP_QA_BUILD=1 retains the exact artifact for deployment; remove it after release verification.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
MODE="${1:-quick}"
[[ "$MODE" == quick || "$MODE" == full ]] || { echo 'Usage: readiness.sh [quick|full]';exit 2; }
WORK="$(mktemp -d "${TMPDIR:-/tmp}/packdee-readiness.XXXXXX")"
PG_STARTED=0
cleanup(){ local result=$?; if [[ "$PG_STARTED" == 1 ]]; then "$PG_BIN/pg_ctl" -D "$WORK/db" -m fast -w stop >/dev/null 2>&1 || true; fi; if [[ "$result" == 0 && "${PACKDEE_KEEP_QA_BUILD:-0}" != 1 ]]; then rm -rf -- "$WORK"; fi; }
trap cleanup EXIT
trap 'exit 130' INT TERM
echo "Packdee source: $(git -C "$ROOT" rev-parse --short HEAD)"
echo "Logs: $WORK"
step(){ local label="$1";shift; local log="$WORK/test-$label.log"; if "$@" >"$log" 2>&1;then echo "PASS $label";else echo "FAIL $label ($log)";tail -20 "$log";return 1;fi; }
PG_BIN="${PG_BIN:-}"
if [[ -z "$PG_BIN" ]];then
  if command -v initdb >/dev/null && command -v pg_ctl >/dev/null;then PG_BIN="$(dirname "$(command -v initdb)")";else
    for candidate in /opt/homebrew/opt/postgresql@18/bin /opt/homebrew/opt/postgresql@17/bin /opt/homebrew/opt/postgresql@16/bin /usr/local/opt/postgresql@16/bin /usr/lib/postgresql/16/bin;do
      if [[ -x "$candidate/initdb" ]];then PG_BIN="$candidate";break;fi
    done
  fi
fi
[[ -x "$PG_BIN/initdb" && -x "$PG_BIN/pg_ctl" ]] || { echo 'NOT TESTED PostgreSQL: install PostgreSQL or pass PG_BIN';exit 2; }
mkdir "$WORK/socket"
step release-preflight env PG_BIN="$PG_BIN" bash "$ROOT/scripts/test-release-preflight.sh"
step init-disposable-db "$PG_BIN/initdb" -D "$WORK/db" -A trust -U "$(whoami)"
step start-disposable-db "$PG_BIN/pg_ctl" -D "$WORK/db" -l "$WORK/postgres.log" -o "-k $WORK/socket -h ''" -w start
PG_STARTED=1
# No production DSN is read, and Go integration tests explicitly bind this temporary socket.
(cd "$ROOT/backend";step backend-postgres env PACKDEE_TEST_SOCKET="$WORK/socket" go test ./... -count=1;step backend-vet go vet ./...)
# Avoid generated Nuxt output and dist changes in the working checkout.
mkdir "$WORK/frontend"
rsync -a --exclude='.env*' --exclude='node_modules' --exclude='.nuxt' --exclude='.output' --exclude='dist' --exclude='.git' "$ROOT/frontend/" "$WORK/frontend/"
ln -s "$ROOT/frontend/node_modules" "$WORK/frontend/node_modules"
(cd "$WORK/frontend";step frontend-typecheck npm run typecheck;step numeric-entry node tests/numeric-entry.mjs;step frontend-proxy node tests/commerce-proxy.mjs;step sku-cart node tests/cart-stock.mjs;step stock-reservation node tests/stock-reservation.mjs;step manual-order node tests/manual-order.mjs;step auto-reply node tests/auto-reply-flow.mjs;step comment-diagnostic node tests/comment-diagnostic.mjs;step carrier-history node tests/carrier-history.mjs;step carrier-cod-reconciliation node tests/carrier-cod-reconciliation.mjs;step carrier-forecast node tests/carrier-forecast.mjs;step shipment-review node tests/shipment-review.mjs;step mobile-viewport node tests/mobile-viewport.mjs;step chat-sound node tests/chat-sound.mjs;step order-push-sw node tests/order-push-sw.mjs;step chat-media node tests/chat-media.mjs;step navigation node tests/navigation.mjs;step inbox-read node tests/inbox-read.mjs;step chat-unread node tests/chat-unread.mjs;step chat-links node tests/chat-links.mjs;step lead-workflow node tests/lead-workflow.mjs;step product-editor node tests/product-editor.mjs;step ad-strategy-evidence node tests/ad-strategy-evidence.mjs;step ad-battle-evidence node tests/ad-battle-evidence.mjs;step packdee-icons node tests/icons.mjs;step reply-editor node tests/reply-editor.mjs;step team-roles node tests/team-roles.mjs;step order-receipt-evidence node tests/order-receipt-evidence.mjs;step order-packing node tests/order-packing.mjs;step order-cancellation node tests/order-cancellation.mjs;step carrier-handoff node tests/carrier-handoff.mjs;step owner-daily-dispatch node tests/owner-daily-dispatch.mjs;step chat-order-errors node tests/chat-order-errors.mjs;step chat-order-suggestion node tests/chat-order-suggestion.mjs;step chat-cart-draft node tests/chat-cart-draft.mjs;step chat-intent node tests/chat-intent.mjs;step chat-draft-scope node tests/chat-draft-scope.mjs;step chat-order-review node tests/chat-order-review.mjs;step checkout-variant node tests/checkout-variant.mjs;step parcel-label node tests/parcel-label.mjs;step business-time node tests/business-time.mjs;step customer-phone-search node tests/customer-phone-search.mjs;step public-order-status node tests/public-order-status.mjs;step public-checkout-recovery node tests/public-checkout-recovery.mjs;step product-share-text node tests/product-share-text.mjs;step return-inspection node tests/return-inspection.mjs;step purchase-return node tests/purchase-return.mjs;step procurement-recovery node tests/procurement-recovery.mjs;step stock-adjustment-retry node tests/stock-adjustment-retry.mjs;step pos-recovery node tests/pos-recovery.mjs
if [[ "$MODE" == full ]];then
  step node-build env NITRO_PRESET=node-server npm run build
  step facebook-session node tests/facebook-session.mjs
  step anousith-screen node tests/anousith-screen.mjs
  step cloudflare-build env NITRO_PRESET=cloudflare-pages npm run build
fi)
(cd "$ROOT";step git-diff git diff --check)
echo 'PASS: isolated automated release gate'
echo 'NOT TESTED: real customer sends, live payments, real shipment creation, physical stock count, real production checkout.'
