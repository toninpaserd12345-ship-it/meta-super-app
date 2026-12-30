# Packdee release readiness

Goal: an operator can work from one customer conversation to a bill, stock deduction, fulfillment and receipt without re-entering the same data. Staff must also be able to sell in POS and receive, damage or count SKU-level stock.

## Current verified baseline (2026-12-30)
- Backend 9a49ac8: GitHub CI/CD success, production health HTTP 200.
- Frontend 1f3aea1: Cloudflare production; authenticated POS, Products/Stock, Orders and Chat surfaces opened.
- Disposable database: multi-product orders, Page/WhatsApp separation, POS idempotency, SKU/location stock, damage, receiving and counting tested.
- Local browser: checkout with two products, insufficient-stock rejection, discount/cash change, chat multi-cart, stock adjustment, 390px viewport.
- Production: h9proMax global quantity 1 but Main Warehouse quantity 0, correctly blocked by POS. Old product stock requires physical count; do not invent inventory or overwrite real stock.
- Actual merchant order and live shipment creation remain unverified. Do not send real customer messages or make test shipments/charge fees in a live merchant account.

## Release gate and next work
Run `bash scripts/readiness.sh full` with installed Node dependencies and PostgreSQL executables. It creates a new loopback-only database/fixtures and isolated frontend copy; generated dist is not changed. If the suite fails, reproduce, fix narrowly, add a regression test and rerun. Do not bypass failed tests.

1. Login, account membership, workspace switching and permission boundaries; unauthenticated requests rejected.
2. Product create/edit, SKU prices, color/size options, barcode/catalog and stock reconciliation; receive/damage/count only through stock actions.
3. POS, online and chat cart: same SKU/warehouse balance, multiple lines, discounts, duplicate/concurrent checkout, receipt totals and cancellation/stock restoration.
4. Shipping: use same Order ID, no double entry, provider-specific fields; test Anousith responses with fixtures, token reuse, errors, and duplicate submission prevention.
5. Auto-replies and channel source: exact Page/WhatsApp identity, saved ad/product binding, message order, duplicate webhook protection; no live sends.
6. Profit/stock/report data: actual verified sales and costs, COD pending versus settled, returns. Separate estimated metrics.
7. Mobile/desktop accessibility and empty/error/loading states; verify real route and HTTP contracts. Avoid legacy UI rework and duplicate menus.
8. Only deploy tested fixes within authorized scope; verify backend CI/CD, cloud frontend artifact and live read-only health. Separate fixture PASS from production verified or not tested.

Stop when these core flows pass end-to-end in isolated tests and production read-only smoke passes, or record exact external/physical-stock blockers. Report only actionable blockers or meaningful completed improvements.

## 2026-12-30 operator UX pass
- POS mobile separates product catalog and cart with sticky cart shortcut; item/SKU lookup uses one tenant-scoped warehouse stock snapshot before selecting products. Cash tender and change are preserved in the order row; retry uses the exact pending request.
- Receipt uses the actual workspace or exact source Page and order warehouse, never a fabricated phone/address or another Page. Receipt link opens details directly, including cash and change, with a distinct printable POS receipt and no POS waybill action. Saved sender details are scoped by workspace/location/source.
- Global shared navigation exposes POS, removes the raw nav label, lightens the workspace, and improves shared product/page/reply record image fallback and focus/target sizes.
- Local browser: eleven active routes at 360, 390, 768, 1440 widths, no document horizontal overflow; auto-reply heading timing needs follow-up confirmation. POS stock 10/5, reject quantity 6 when only 5 available; two items, discount, tender and change reconcile; direct receipt shows shop name and actual line totals. No actual live sale or printed paper.
- Next prioritized pass: inspect and improve Login, Chat (composer + source/checkout), Products/Stock, Orders/Shipping, Meta Pages, Reply Sets/Auto Reply, dashboard and Settings individually; not all screens have been redesigned yet. Validate actual UI action/response/DB records, RBAC, workspace, currency, stale state, duplicate requests, error states and reports. Avoid inventing defaults; no live writes.

## Stock workflow follow-up
- Production e287b92 deployed, backend CI/CD run 52773591681 success, Cloudflare production deployment 7235fcd9, live POS shown. All five legacy products in Tonxay's main warehouse have no warehouse stock record, correctly labelled and blocked until physical count.
- Local next release: one Receive/Damage action supports multiple SKU quantities; every variant must be entered for physical count, exceeding current SKU damage balance is blocked, adjustment request fingerprint disallows altered retries, DB transaction rolls back entire invalid batch. History includes exact SKU before/after/delta.
- Disposable DB tests passed duplicate and mismatched request, batch +5 and invalid damage rollback, cross-account stock snapshots. Actual mobile fixture 390px: two colors 4→6 and 6→9, total 10→15, history +5 correctly displays each SKU; incomplete count and excessive damage disabled. No actual inventory altered.
- Next: test direct Chat-to-Order actual variant selection and checkout using synthetic stock, then same-order Shipping/Tracking and report reconciliation.

### Production Web QA — 2026-12-30 22:01 ICT
- Product QA-20261230-01 ("QA TEST — not for sale") created exclusively in the production Web UI: synthetic photo, barcode, category, LAK prices, cost, packing cost, weight, target profit, min stock and description. Black M 2 @ 100000, black L 3 @ 110000, white M 4 @ 100000, white L 5 @ 110000; warehouse count 14, movement +14. Product re-open/search after navigation verified persistence; no other SKU was changed.
- POS Web verified each SKU balance and price; 3 × 110000 = 330000, discount 10000, cash 350000, change 30000; max quantity 3; cart cleared without sale.
- Chat and manual Orders Web reproduced incorrect display of product-wide total (14) for SKU (white L 5 / black M 2), plus unsafe default paid in Manual Order. Local fixes: shared warehouse SKU availability lookup, exact per-SKU display/quantity guard, missing SKU maps fail closed, scoped header, explicit unpaid defaults, no prepaid amount for unpaid transfers. Go/PostgreSQL and TypeScript isolated release gate passed; production redeploy and repeat browser verification still pending.
- Role audit: Owner wildcard; Admin/Manager have pages:connect; Member has orders:read/create/update but is blocked by pages:read/connect on POS and orders in FE and BE; Viewer has orders:read yet Orders nav/API requires pages:read. Separate sales permissions from Meta connection; do not grant Staff page connection/ads/account settings, cost or profit access by convenience. Verify role-specific catalog/receipt/order payloads and tenant scopes with disposable identity tests before release.
- Seller Center workflow target: product/master data and variants; location-specific quantity and movement history; order capture; fulfillment and tracking; payment and COD settlement; profit reporting. Keep each action at its natural page, no duplicate entry. Real account/role impersonation, production order completion, real carrier booking and customer communications NOT TESTED.
- 22:09 ICT RBAC local regression: orders read/create route guards now use existing commerce claims; POS/navigation match. Authorized member uses scoped catalog/stock and strict POS/manual sales, viewer reads orders only, owner retains catalog cost; member gets no unit costs/profit, cannot connect Meta, adjust stock, or change order/payment status via the existing manager-only route; foreign workspace denied. Authenticated Fiber + disposable PostgreSQL test passed. Frontend typecheck and focused release gate passed. No live role change.
- Reference for seller workflow (not visual copying): [Lazada University seller learning journey](https://university.lazada.com.my/?hotContent=tab1&newSellerTraining=tab1) and [Lazada Seller Center](https://sellercenter.lazada.com.my/portal/register/lazmall/joining) separate catalog setup (single/bulk) and fulfillment; Packdee adapts for social storefront chat, POS, SKU stock and carrier fulfillment. Signed-in Lazada seller UI was not inspected.

- 22:36 ICT: resumed interrupted isolated build: Node production target, Anousith screen/SSR/error regression and Cloudflare production build all PASS. Prior Go/PostgreSQL, role, SKU, TypeScript and focused regression gate PASS. Candidate not deployed yet.

### 22:46 production verification — 4898c6a
- Backend CI/CD completed successfully; matching Cloudflare Pages deployment 00e2149d live. Initial browser retained previous deployment JS entry, fresh canonical URL loaded new asset and controls worked.
- QA product persisted with exact 4 SKU balances 2/3/4/5. Batch receive +1 Black M +2 White L → total 17; batch damage reversal -1/-2 → 14. History verified one receive +3 and one damage -3 with per-SKU before/after values. Synthetic QA stock only.
- Real Web Manual Order: default COD unpaid, Black M Stock 2 and increment capped at 2. Quick Order (owner's own existing FB chat): White L Stock 5, price 110000. Both forms cancelled; no order/payment/shipment created. Shipping settings and Anousith connection showed connected.
- Actual staff/viewer browser sessions, order completion and carrier booking not yet verified; synthetic RBAC, carrier SSR and DB tests passed.

### Next local iteration
- Add private no-store response header for SSR (hashed static assets retain cache), manual order replay of exact pending request after timeout and unit regression, Viewer report edit controls removed, explicitly tenant-scope Profit requests and defer report loading until opened. Reconcile prepaid amount on non-COD payment changes and persisted actual shipping/fees/return costs with Profit; isolated Go/PostgreSQL regression passed.
- Current user requested actual shipment to self; recipient phone, real item/qty, exact origin/destination and COD/payment choice pending. Confirm dimensions and fee before irreversible real carrier submission; do not treat synthetic QA inventory as physical goods.

### Simplified delivery UX — local iteration (23:07 ICT)
- Merchant feedback: branch selection and the same recipient address should not be entered twice. Use Anousith's domestic branch flow, add Packdee cart data and support alternate carriers/pickup.
- Quick Order and Manual Order share the delivery choices. Anousith has direct branch search with optional province/district filters, and no duplicate free-text address; confirmed orders derive the branch address from the workspace's validated directory. Explicit customer preference saved in the authenticated Page+sender lead; explicit origin preference saved per warehouse, using the same committed shipment-draft transaction. Different sender/channel and tenant cannot overwrite another default.
- Carrier preparation reuses selected destination, recipient name/phone, parcel item name/color/size/quantity and product weight snapshot (estimated; packed weight must be confirmed). Recipient edits are optional. Shared directory cache is workspace scoped; carrier validates actual branches again.
- Other providers have manual-address and tracking workflows, no fake automatic integration. For store pickup omit carrier fields/shipping fee and COD; cash at pickup remains unpaid until collected. Test ensures actual another-provider COD and pickup without COD.
- Local Go/PostgreSQL/TypeScript and regression gate PASSED after these fixes. Latest frontend production artifact rebuild/SSR check pending. No new release deployed and no real carrier booking; user's existing draft remains on previous Web release pending payment/parcel measurements and final confirmation.

- 23:09 ICT: latest shared delivery choices and pickup changes passed focused Go/PostgreSQL, TypeScript, Node production build, Anousith SSR and Cloudflare production build. Ready for approved release.

- 23:32 ICT: Quick/Manual Order now expose editable Anousith origin and destination before confirmation. Origin is validated against the workspace directory and stored on the order; optional warehouse preference persists atomically. Shipment form uses this snapshot, editable before booking. COD review explicitly separates item subtotal, discount, customer shipping and carrier freight; settlement UI calculates net after recorded freight/fees, not verified remittance. Full isolated gate PASS (PostgreSQL, Go vet, typecheck, proxy, SKU, manual retry, automation, shipment, Node build/SSR, Cloudflare build). Production origin UI and real remittance not yet verified.

- 23:50 ICT: Mobile visual viewport keyboard patch and accessibility zoom, new encrypted Web Push per-device opt-in for Order notifications (transactional outbox, current tenant membership permission recheck, preference opt-out, endpoint allowlist, one installation binding, VAPID stable installation key / explicit env override), PWA manifest and notification-only worker; incoming Chat text/media sound is enabled by default after browser gesture, scoped to workspace and duplicate MID, with mute control. No customer details in OS alerts; no caching of authenticated pages. Full isolated gate PASS incl synthetic notification, viewport, sound, Node/Cloudflare production builds. Physical iOS keyboard and actual OS push delivery require real device permission; no live notification or customer message sent during testing. Dedicated VAPID keys WEB_PUSH_PUBLIC_KEY, WEB_PUSH_PRIVATE_KEY, WEB_PUSH_SUBJECT override installation-derived fallback; WEB_PUSH_DISABLED=true stops dispatch. iOS must install to Home Screen and opt in.
