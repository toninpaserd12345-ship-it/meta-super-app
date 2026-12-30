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
