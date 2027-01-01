# Packdee — end-to-end product and UX review (2027-01-02 ICT)

**Release gate:** keep changes local/dev until the owner-requested audit and remediation pass is complete. Do not push main or deploy an individual partial fix. Production baseline FE `20753d8`, BE `a4cb46c`. Evidence labels: OBSERVED = actual signed-in Web; CODE = source review; PASS = exact tested code; OPEN = still requires work; NOT TESTED = not exercised. Never mark a route complete merely because it renders.

## Priorities and observed issues

| ID | User/job | Evidence | Problem / acceptance | Status |
|---|---|---|---|---|
| F01 | Owner / finance | Actual Web 01:22–01:31 | Profit below first viewport; highest priority actual profit/loss, actual sales, real cash and forecast visible with concise meaningful colors; show incomplete profit as unverified not 0. | OPEN |
| F02 | Owner / finance | Actual 01–02 Jan: POS receipt 220,000, COGS 120,000, packing 4,000; Ads fetch unavailable during audit | Distinguish actual sales, cash in, carrier-collected pending bank, recoverable merchant COD, external reference, fees, expense. Ads unavailable makes exact profit unavailable; investigate fetch and retry. | CODE/PASS local (mixed COD and return-loss tests), live release NOT TESTED |
| F03 | Accountant | Source+prior official report: 03 Dec–02 Jan freight 923,000 LAK (origin 0, destination 923,000) | Pull all fees by date; distinguish shop-paid origin/freight deducted from COD/receiver-paid/returns/forward; do not count merchant-funded COD as sales. Include known loss even without receipt. Reconcile mixed batches with bank. Unverified child fees remain pending allocation, not zero. | CODE/PASS local; live release NOT TESTED |
| P01 | Inventory / sales | Products live: 6 cards; only total stock/price, sizes/colors hidden in detail | Show size/color/count overview directly on product card, label catalog quantity vs warehouse actual availability; overflow with +N; do not show unknown as zero; use correct price range. | OPEN |
| P02 | Cashier / POS | Live one sellable QA product; selector shows black M 0, black L 1, white M 3, white L 4; product tile shows only 8 | Display variant availability in catalog at selected warehouse, color/size and counts visible without clicking. Keep actual disabled SKU, stock checks, checkout and receipts intact. Price from available variants not oversized. | OPEN |
| P03 | Inventory / POS | H9 catalog quantity 1 but warehouse stock uncounted; 5 uncounted products; QA product labeled not for real sale is selectable | Distinguish catalog from warehouse on-hand and sellable, role-safe count task; do not alter/disable QA fixture or real inventory without owner action. Verify production test-item visibility policy. | OPEN |
| C01 | Chat staff | Actual Web own conversation: large blue image occupies almost whole visible conversation | Bound attachments to useful preview size with full-size view. Preserve system keyboard, scroll anchor, optimistic outbox; native iOS/Android physical validation. | OPEN |
| C02 | Chat staff | Actual DOM: suggestion prices `185000 LAK`, `50000 LAK` unformatted; some shortcut hit targets 33px, image view 24px | Format numbers using selling price/currency (not raw strings), minimum accessible touch, recognizable names before internal codes, prioritize reply and create order. | OPEN |
| C03 | Chat staff | Actual Web 584 conversations, 580 new workflow, 4 unread; hidden overflow workflow chips | Clarify unread vs sales workflow, visible filter with no repeated selection; verify unread/notification, reply comments and private product link (no real sends during audit). | OPEN |
| O01 | Packing | Actual Orders 02 Jan: waiting 0, packed 1, handoff 0; clicking packed reveals 1 row; denominator 1/4 unclear | Explicit filtered results, date basis, carrier/contents/COD/fees obvious. 3 internal steps only; carrier stages remain canonical. Verify packing, single/batch PDF, handoff, branch confirm. | OPEN |
| O02 | Owner overview | Actual Web month selected but "today" work, giant empty panels, no financial summary above fold | Clear today vs chosen period; surface top work exceptions, money / orders and net profit first, no duplicate dashboard. | OPEN |
| R01 | Logistics | Prior verified imported 2030 parcels; history-only external bills | Exact status filters, real carrier references; replacements, splits, forward, returns, lost/damaged, fees and advance reconciliation. No order duplication or fabricated stock/revenue; verify same-tracking branch and requested-only parcels. | OPEN |
| A01 | Auth/RBAC | Existing routes and role claims | Modern login, native-feeling navigation, least privilege, tenant isolation; every role screen and action validated. No broad permission widening. | OPEN |

## Route coverage — each row must pass visual, behavior, data and accessibility audit

Use real Web for read-only observation; exercise destructive/money/shipment/messaging actions only in disposable QA with fixture accounts. Verify 360/390/430/768/1024/1470 px where supported, on real iOS/Android when available. Test loading/empty/error/stale/retry, keyboard, back navigation, browser/PWA, locale, formatting, contrast, action accessible name and 44px target. Check API input/output, DB evidence/tenant boundaries, no duplicate mutation, correct totals and filters. Record status with date, evidence and reviewer; no invented production fixtures.

| Route group | Routes | Primary purpose | Evidence / state |
|---|---|---|---|
| Entry | `/login`, `/onboarding`, `/meta-oauth-loading`, `/meta-oauth-complete` | reach permitted workspace; clear recovery and session | OPEN |
| Navigation | `/`, `/orders/owner-overview`, `/orders/operations`, `/[section]` | owner operational priorities and canonical route navigation | first pass actual / and operations; remaining OPEN |
| Chat | `/live-chat`, `/leads`, `/replies`, `/replies/[id]`, `/auto-replies`, `/automation-guide`, `/meta-pages` | respond, inbox triage, templates and channel setup | live-chat observed; remaining OPEN |
| Catalog & selling | `/products`, `/pos`, `/checkout`, `/product-info` | stock/variant availability, cart, checkout, share | products and POS observed; remaining OPEN |
| Warehouse | `/warehouses`, `/orders/stock-insights`, `/orders/stock-transfer`, `/orders/procurement` | count/adjust SKU, damaged stock, supplier, transfer | OPEN |
| Orders & carrier | `/orders`, `/orders/carrier-inbox`, `/orders/carrier-history`, `/orders/carrier-performance`, `/orders/returns`, `/orders/redispatch` | pack, print, hand off, status sync, exception management | orders observed; remaining OPEN |
| Customers | `/orders/customers`, `/orders/customer-history`, `/orders/customer-insights` | customer and phone history, repeat order and source | OPEN |
| Finance | `/orders/finance`, `/orders/cod-provider`, `/orders/cod-remittances`, `/orders/profit-statement`, `/orders/ad-profit`, `/orders/staff-performance` | profit, cash, remittance and accounting evidence | finance observed; remaining OPEN |
| Ads | `/ads`, `/ads-battle`, `/ads-intelligence`, `/ads-playbook` | spend/performance and evidence based action | OPEN |
| Settings | `/settings`, `/settings/anousith`, `/settings/shipping`, `/settings/billing`, `/settings/notifications`, `/settings/team`, `/settings/warehouse-access` | connection and operational preferences, permissions | OPEN |

## Release procedure

1. Complete evidence collection and rank P0 correctness/security > P1 task usability > P2 visual quality. Document each route and action with verified states.
2. Fix source in scoped local commits. Use clear labels, explicit money units and semantic status colors (profit green, loss red only with sign/text, unknown neutral/amber); no decorative controls. Preserve stable data contracts and isolate generated dist.
3. Run all backend DB integration + typecheck + frontend tests + Node/Cloudflare builds; test exact artifact via web and roles. Verify no duplicate fees/COD/stock/order, no unsupported production action. Keep real mobile check distinct.
4. Only deploy after remediation/QA checklist is satisfied. Verify exact commit frontend and API health and real Web regression. If blocked, state exact blocker and keep release candidate local rather than claim done.
