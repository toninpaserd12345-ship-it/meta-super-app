# Packdee production Web audit — 1 January 2027
Release observed: 13a70d5 (backend and frontend), authorized QA account; real Web navigation, no credential or customer records in this report. Date/time ICT. User requests collect findings first and release one tested batch, not individual deployments.

## Evidence and scope
- 32 route visits on production at 390×844; / and /orders/owner-overview render the same page. All rendered without document horizontal overflow (390=390) or visible HTTP 403/500. Main and management routes additionally checked at a 738px viewport. This is smoke/render evidence, not proof that every button or every role works.
- Routes: /, /live-chat, /orders/operations, /leads, /orders/customers, /orders, /pos, /products, /warehouses, /orders/finance, /meta-pages, /replies, /auto-replies, /settings, /orders/owner-overview, /orders/customer-insights, /orders/customer-history, /orders/stock-insights, /orders/stock-transfer, /orders/procurement, /orders/carrier-inbox, /orders/returns, /orders/carrier-performance, /settings/shipping, /orders/cod-remittances, /orders/profit-statement, /orders/ad-profit, /orders/staff-performance, /settings/team, /settings/warehouse-access, /settings/notifications, /settings/billing.
- Browser logged in using user-authorized test account. No protected credential stored. Actual own Chat test: selected QA shirt Black M (stock 0; price 0 shown incorrectly), selected Black L (stock 2; 110,000 LAK; Next enabled). Real temporary reservation succeeded; shipping step populated saved origin and destination, COD 110,000 LAK, submit enabled. Used Edit items and Cancel, reopened and confirmed stock still 2. No permanent sale or message sent.
- POS actual QA product: Black L selectable, 110,000 LAK cart; Exact cash calculated 110,000 and enabled checkout; removed draft item, no payment or invoice. Five catalog items not counted in Main Warehouse; H9ProMax product total 1, warehouse dialog explicitly uncounted. The product list's global count must not be conflated with warehouse availability. Kito listing 169 LAK should be owner-verified, not silently changed.
- Dashboard date 7-day selection 26 Dec–1 Jan returned 3 orders and estimated sales 432,000 LAK; matches known orders 112,000+220,000+100,000, not actual realized profit.
- Carrier inbox actual Web date 30–31 Dec Sync returned one existing parcel awaiting branch acceptance, correct known own 8263654208485; search and status filter, selection, generated 1-page PDF for actual label (8,000 carrier fee; COD 112,000). Ready status and download/open controls visible. No new shipment, payment, customer send or physical printer test.
- Orders real packing lanes 2 awaiting, 0 packed, 1 handed over (POS pickup historic). Found caption incorrectly says carrier received for pickup, despite delivery type “pickup/no carrier bill”. Do not create fake carrier acceptance.
- Reply set actual unsaved draft: name/text, duplicate, delete duplicate, preview showed expected text and “not sent”; cleared temporary fields, no save/send. List repeated active/total/item counts.
- Automation new editor and page selection, target list read; toggling “0 selected” hid available campaign choices. Turning it off showed real saved campaign targets and conflicts. No activation or save.
- Returns page correctly indicates no returned orders, history blank without explanation. No physical inspection performed.
- Product new form opens and required name prevents save; variant/price/cost, SKU and supplemental sections. H9 warehouse dialog confirms uncounted and shows receive/damaged/physical count, Save disabled until valid input. No count or cost changed.
- iPhone actual owner screenshot shows native keyboard opens and visible composer. iOS Done/check accessory is controlled by system; not a confirmed PWA bug and no verified CSS fix. Custom in-app keyboard cannot follow OS-selected IME/languages exactly. Do not replace native keyboard by default or claim removal.

## Batch findings
| Priority | Observation | Remediation in single batch |
|---|---|---|
| P1 | Chat auto-selects unavailable first SKU; 0 stock presents 0 price | Choose real in-stock variant initially, preserve user selection, show real price/out-of-stock |
| P1 | Five real products have no warehouse stock row; H9 global 1 vs Main warehouse uncounted | Distinguish uncounted from counted zero, link to physical count; never fabricate or transfer stock |
| P1 | Clear rejection loses Chat order draft; generic error hides reason | Keep draft on confirmed rollback, safe reason, explicit permission gates; preserve unknown-outcome retry |
| P1 | Manual confirm gate may reject reserved stock due to availability after hold | Permit existing valid reservation to reach server's authoritative transaction; expiry handled |
| P2 | Order queue third lane mislabeled POS pickup as carrier accepted, cluttered top | Row-specific actual pickup/own delivery labels; keep three lanes, compact connected status and filter controls |
| P2 | POS variant list native black button borders | Reset native chrome with accessible focus |
| P2 | Reply list triplicate counts | One compact enabled/total subtitle |
| P2 | Automation 0 selected toggle hides real target list | Disable empty selected-only filter; keep unfiltered choices accessible |
| P2 | Returns inspection history blank on empty | Explicit truthful empty state |
| Data review | Kito AG29 169 LAK catalog price | User verifies correct currency/price; no automatic edit |

## Acceptance gaps
Production authentication and above named actual read-only/reversible actions passed. Actual final order checkout/stock mutations, staff role sessions, full finance reconciliation, other-carrier contracts, real customer messaging, automation activation and physical printing remain unverified in this audit. Verify dangerous actions using disposable data/DB and real browser, not production financial or external effects absent specific authorization. Original 48 acceptance criteria are independent; do not infer 32/32 route smoke = full QA. User requested no incremental deploy; batch all changes, run full isolated gate, actual synthetic mobile flows and recheck deployed views after exact release.

## Deployed result and follow-up
- Combined release 3fb00e3, full isolated gate 38/38, backend GH run 53076476624, Cloudflare Pages https://fd23f514.meta-super-app-frontend.pages.dev. Actual production retest after deploy: QA shirt auto-selected Black L, Stock 2 and Next enabled; H9ProMax now displays uncounted warehouse explanation and direct stock-count action. No real sale or stock modification.
- Additional production controls checked: own customer phone history 3 orders and correct linked carrier bill; team invitation editor opened, role chooser displayed, cancelled; warehouse access page opened without modifying privileges.
- User 09:36 new feedback: navigation must work like a mobile app. Existing hardcoded back links sent customer/finance reports to Orders incorrectly; Chat query replaced history rather than pushing conversation. Local navigation candidate fixes semantic Back and scoped tab/list memory; QA pending.
