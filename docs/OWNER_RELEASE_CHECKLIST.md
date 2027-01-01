# Packdee complete business system — acceptance tracker
As of 2026-12-31 20:26 ICT, release 8381c1a. Scope includes all original 48 acceptance checkpoints agreed with Tonxay. A checkbox means its stated workflow was verified in production Web, not merely local build or synthetic Web. 12 modules, 48 checkpoints: 10 production-Web verified; 36 implementation candidates requiring complete workflow acceptance; 2 material provider-contract gaps. 38 checkpoints remain open; no full module closed. The 34/34 automated release gate is separate from this tracker. Test fixtures must not become real sales; no duplicate carrier bookings or external messaging without scope.

## 1. Owner Dashboard
- [ ] 1.1 Daily/monthly overview by workspace, channel, and branch; distinct sales, actual funds, COD receivables, expenses and provisional margin.
- [ ] 1.2 Prioritized work queue, unread messages, packing, failed sync, overdue delivery, returns and unsettled COD with drilldowns.
- [ ] 1.3 Cash flow, working capital locked in stock/COD, payables, deadlines and reconciliation evidence.
- [x] 1.4 Mobile and desktop owner overview with consistent typography, compact filters, real data/freshness and no horizontal overflow.
## 2. Ads / marketing
- [ ] 2.1 Multiple connected Meta ad accounts with exact per-account/date/timezone/FX spend coverage.
- [ ] 2.2 Verified Ad→Campaign→Account→Page→Product→Order attribution, unattributed and unknown costs separate.
- [ ] 2.3 Profitable channel/creative comparisons and stop/scale recommendations from actual margin after returns, not ROAS alone.
- [ ] 2.4 Funnel from Chat→Order→delivery→settlement, per channel and time period, with no double counting.
## 3. Inbox and automation
- [x] 3.1 Verified real own Facebook conversation cold/deep link opens; no SSR 500.
- [ ] 3.2 FB/IG/WA multichannel, message and attachment history, reusable files, notifications + sound on actual supported mobile/PC.
- [ ] 3.3 Auto replies, precise ad/product bindings, order confirmation opt-in and recipient/window guards verified end-to-end (confirmation deployed, real new-order proof pending).
- [x] 3.4 Real carrier bill sent to authorized own chat; exactly one visible row after echo dedup, official tracking link correct.
## 4. Orders and POS
- [x] 4.1 Real Web own Chat order created once, correct product variant, qty and intended COD; exact order ID recorded.
- [x] 4.2 Two-step items→delivery/payment; edit item quantity/back without losing fee and draft data in real Web.
- [ ] 4.3 POS checkout of multiple products and payment methods with accurate invoice/receipt, role permissions, discounts and refunds.
- [ ] 4.4 Orders from direct carrier/manual/pickup/multiple channels linked safely, customer/order/parcel identities and retry idempotence proven.
## 5. Products and stock
- [x] 5.1 Real Web variant stock after authorized QA order: black L 3→2, total 11→10.
- [x] 5.2 Folded package dimensions and weight saved and prefilled in real shipment; editable.
- [ ] 5.3 Multi-warehouse inventory, reservation, SKU color/size, transfers and count/adjustment; audit movements, prevent oversell.
- [ ] 5.4 Return receiving/inspection, sellable vs damaged/lost, low stock checks, valuation with cost snapshots.
## 6. Purchasing
- [ ] 6.1 Suppliers and purchase order with item/SKU, quantity and currency; partial receiving.
- [ ] 6.2 Landed cost, inbound freight, duties, discounts, allocated cost per SKU.
- [ ] 6.3 Supplier payables, payment reconciliation, purchase returns and documents.
- [ ] 6.4 Replenishment recommendations based on sell-through, stock days, lead time and cash requirements.
## 7. Shipping
- [x] 7.1 Real Packdee→Anousith one approved parcel, correct sender/recipient/origin/destination, carrier returned real tracking.
- [x] 7.2 Official bill and fee checked in actual Anousith Web, carrier requested/awaiting acceptance distinct from transit.
- [ ] 7.3 Anousith→Packdee external bills with date pagination, exact IDs, safe linking and no stock/revenue double counting. Actual Dec01–31 Sync succeeded in ddb31a3: 104 distinct parcels, 1 linked and 103 unlinked. c381b58 verified provenance filters; external bill adoption/financial/stock effects still need full acceptance.
- [ ] 7.4 Returns tracking and receipt confirmation, real fees/route, additional carrier/cross-border/home delivery/pickup per adapter.
## 8. Finance and COD
- [ ] 8.1 Actual payments, deposits, cash change, transfer evidence, refund and unpaid amounts; financial dates.
- [ ] 8.2 COD receivable and real remittance batches (all/confirmed/transferred), gross/deductions/net, actual bank evidence and partial matching.
- [ ] 8.3 Actual freight payer, carrier/COD fees, returns/insurance, import costs, packaging, recurring expenses, no double deduction.
- [ ] 8.4 Daily/monthly close and export, exception review, receipt/refund and expenses reconciliation; cash not inferred from fulfilled status.
## 9. CRM
- [ ] 9.1 Workspace-normalized phone lookup with channel identity, linked/unlinked external parcel histories and no automatic merge by phone alone.
- [ ] 9.2 Customer lifetime value, purchase/repeat/return and pending order history, editable default address with consent.
- [ ] 9.3 Follow-up work queue for unresolved orders/chat, safe opt-in messages and channel window compliance.
- [ ] 9.4 Retention and segments, cross-sell insights based on actual purchases, access/suppression and privacy controls.
## 10. Staff and roles
- [ ] 10.1 Default least-privilege roles and exact backend + UI enforcement, tenant and branch isolation.
- [ ] 10.2 Staff queues, sales performance, order handover, commissions and clear attribution.
- [ ] 10.3 Audit log for order/stock/payment/role/automation modifications, actor and timestamps.
- [ ] 10.4 Actual Owner vs authorized Staff E2E incl POS receipt, denied other tenant and restricted finance actions.
## 11. Reporting and intelligence
- [ ] 11.1 Actual realized vs estimated gross, revenue, COGS, spend and net profit per SKU/Ad/Page/account/branch; completeness and currency.
- [ ] 11.2 Return rate, overdue parcels, courier service/fee/remittance performance and problem resolution drilldown.
- [ ] 11.3 Stock forecast, dead inventory, working capital, break-even price and product recommendations with uncertainty.
- [ ] 11.4 Reports/exports with exact date/source, alerts for loss/negative stock/duplicate bills/missing payments/ad spend, no invented data.
## 12. Settings and security
- [x] 12.1 Actual Web access to Packdee and authorized Anousith session reuse (same merchant) during QA.
- [ ] 12.2 Workspace/saved origin/destination defaults, multi-carrier configuration, session expiration/reconnect and 429 controls.
- [ ] 12.3 Mobile/PC Web push permissions/sound, uploads dedup and retry, full responsive QA, accessibility and localization.
- [ ] 12.4 Backup/restore test, migrations and rollback safety, tenant security and monitoring, release CI and operational runbook.

## Release reporting
Report counts when meaningful milestones change. Separate verified Web, passed local fixtures, and blocked/unverified. Keep user updates in Lao with technical terms English. Prioritize external bill adoption and reconciliation → COD remittance and returns → staff and POS full flow → profit/owner dashboard → procurement/forecast and remaining tests. Never mark a module fully complete until all four pass and no critical blocker remains.


## Evidence reconciliation at 20:26 ICT

- **Production baseline 8381c1a:** GitHub Actions run 52967800421 completed, exact backend image and healthy API confirmed; Cloudflare deployment https://5e901b36.meta-super-app-frontend.pages.dev. Full isolated automated gate 34/34 passed. Production mobile chat at 390×420 rendered the focused composer at the bottom without overflow; physical iPhone layout remains awaiting owner verification.
- **1.4:** production owner overview on desktop 1280 and mobile 390, actual source data, honest unknown cost/operating contribution, period controls and no overflow, documented in UX_REDESIGN_STATUS.md.
- **7.3:** real Anousith Dec01–31 activity visible (104 unique parcels, 1 waiting branch acceptance, 8 accepted/in process, 89 delivered, 6 returned; 1 linked/103 unlinked); source filtering independently verified. No external bill adoption or real stock/revenue effects were performed in that production check.
- **3.2 / 3.3 / 12.3:** Comment Inbox deployed, opens without error, new signed Page comments only. Synthetic public/private text reply, durable claim and tenant guards verified; real incoming comment and customer reply still need evidence. Plain text chat queue, delayed-response UI, distinct client UUIDs, no automatic retry on unknown outcome passed synthetic Web. Production icon v4 served; actual device notifications, media/WA/IG and iPhone physical keyboard still require device/provider checks.
- **4.3 / 5.3 / 5.4 / 6.1–6.3 / 8.1–8.4 / 9.1 / 10.4 / 12.4:** local synthetic Web and disposable PostgreSQL evidence in OWNER_LOCAL_QA.md is meaningful but not production workflow acceptance. Production restore/payment/physical stock actions were not executed.
- **Remaining material contract gaps:** 7.4 automatic real other-carrier, cross-border/home-delivery integrations and 8.2 external automatic COD remittance batch import/reconciliation. Manual workflows exist; do not imply real provider contracts are verified.
- All remaining unchecked items may have code, read-only live UI smoke, local fixtures, or partial end-to-end evidence. Promote individual checkpoints only when all their stated acceptance criteria are evidenced. Do not use old history or test transactions for real profit.

### Parcel label printing (Dec 31 Dev candidate)
- Orders and Carrier Inbox: single or selected batch (up to 100), actual Code 128 barcode, 100×150 mm thermal / A4 fallback, one parcel per page, duplicate filtering. Carrier-confirmed numeric tracking only for automatic labels; manual labels explicitly use internal order ID. Carrier official bill link remains separate. Synthetic two-label Web preview fits 378×567 CSS px each; independent ZXing decodes actual rendered bar runs. Actual Dev Web with 3 synthetic Orders: select 2 verified, no selection for pending tracking; single preview 1, batch 2. Carrier Inbox batch also shows 2 correctly. Official carrier label has identical Code 128 bar pattern (34/34) for verified test shipment. Replaced popup with in-app preview for PWA; no shipment or physical printer action. Physical printer, carrier scanner and deployed Web flow remain unverified.

### Parcel PDF export (Dec 31 21:28 ICT Dev)
- Replaced unreliable browser printing with client-only downloadable PDF, 100×150 mm thermal and A4 exact dimensions, 1 page per parcel, 1–100 distinct selected labels. Preview/export both use the app's --font-family (Noto Sans Lao/Thai); browser renders Lao marks at 300 dpi, vector Code 128 overlaid and no customer data sent to a remote PDF service.
- Actual Web synthetic Orders batch thermal PDF 2 pages, Carrier Inbox A4 PDF 2 pages, 390px mobile Carrier Inbox single thermal PDF 1 page. Files downloaded via UI; PDFKit renders all pages, independent Apple Vision decoded exact sample tracking on all 5. No horizontal overflow at 390px. Real iPhone printer not exercised.

### Dec31 23:41 / Jan1 03:32 ICT production bills
- Backend aa76e3e exact GitHub run 52998789363 healthy; isolated 35/35; queued verified bill worker avoids invalid/duplicate/ambiguous sends. Actual customer send still needs authorized production evidence.
- Frontend 651edb9 unified bill view deployed, superseded by 5bc763ffe6b02ab4b849aab43312c07c1402fb84, Cloudflare production https://dfa18141.meta-super-app-frontend.pages.dev (dfa18141-4601-476f-903f-baf3aa4867b0). Exact full isolated gate 35/35. Actual Anousith Web reference observed: status tabs, parcel item/fee/COD/recipient/route, official document sections and bottom barcode. Packdee preserves its own identity and authoritative official bill links.
- Synthetic exact Web 11 mixed bill records, delivered filter 1, linked search 2 records / 1 label; thermal PDF generated 1 page, A4 generated 8 distinct pages in preceding layout-identical PDF build. Final PC selectors 225px each and mobile width/scrollWidth 390px; existing duplicate route removed from receipt address. Opening downloaded PDF was blocked by automated browser policy; real device PDF open/print and authenticated production Web acceptance are outstanding.
- No new live shipment/customer send/payment/stock mutation. 10/48 actual acceptance, 36 implemented candidates requiring complete workflow QA, 2 provider contract gaps remain.

### Jan 1 09:04 ICT — dispatch & packing candidate
- Prior 7b0050f local exact full gate retried PASS 35/35; 390px carrier/Orders verified, print selection 1 and 8 distinct label previews. Not deployed because newer user feedback supersedes the seven-lane queue.
- New local candidate: three packing lanes (await packing, packed, handed over), ICT dispatch date with overdue open work visible, independent narrow audited packing API and warehouse scope, actual carrier acceptance distinct from REQUESTED/LOCKED. Own delivery and pickup/manual handoff explicit. Sales PDF available to every saved Order; actual new UI/DB full QA pending. No production mutations.
