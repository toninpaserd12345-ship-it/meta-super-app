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
