# Packdee: shipping work plan, January 1 2027

## Goal
One order entry, reliable inventory, verified carrier tracking, proactive follow-up for staff, and bank-reconciled profit. Staff only fill missing facts or approve exceptions. Merchant-owned historical bills are display-only, except a specifically verified replacement lineage of a Packdee-originated parcel. Align all carriers on a common core without pretending that other carriers expose Anousith operations.

Status: V = capability observed in actual Web/real carrier evidence; T = implemented and isolated QA passed, further full real workflow required; B = exact external contract needed; P = work pending. The 28 checkpoints below are shipping-specific, not the prior 48-point whole-system checklist or the 42 automated release gates.

| # | Area | Checkpoint | Status/evidence |
|---|---|---|---|
| 1 | Carrier setup | Per-workspace Anousith login and persisted session | V – real connected account works |
| 2 | Carrier setup | Branch, province, category directory | V – actual provider operations verified |
| 3 | Carrier setup | Multiple carrier adapter/manual shipment/store pickup | T – base workflow; other automatic APIs not verified |
| 4 | Carrier setup | Direct current carrier rate/COD fee by route, size, weight, discounts | B – actual calculator observed; exact rate/fee API not yet captured; no guessed fee |
| 5 | Order creation | Products/variants/quantity/stock reservation before booking, separate shipping step | T – isolated flow; full end-to-end scope remains |
| 6 | Order creation | Default packing dimensions/origin, editable destination | V – actual saved defaults and previous test shipment |
| 7 | Booking | Create actual Anousith shipment once, official tracking | V – actual verified shipment 8263654208485 |
| 8 | Booking | Idempotency, ambiguous response recovery, duplicate prevention | T – DB and browser fixture QA |
| 9 | Booking | Single/batch printable PDF labels with official barcode | V – Web/PDF verified; no fake Anousith tracking |
| 10 | Booking | Physical thermal/A4 printer scan on real device | P – hardware still unverified |
| 11 | Customer | Send official bill/tracking link from actual chat | V – one actual authorized bill delivered; do not imply all channel cases verified |
| 12 | Carrier history | Retrieve all old carrier bills and show verified original links | V – 2,030/2,030 stored, 1 linked and 2,029 external-only; full real bill details / exact original link and 100-row picker verified in production Web (75e6890) |
| 13 | Carrier history | Prevent external bills becoming new sales/stock/finance | T – 2669b96 deployed; UI verified view-only, external adopt/link rejected by API code; no live destructive test |
| 14 | Packing | Waiting pack / packed / handed to carrier with actual event dates | V – live dashboard/queue verified, separate from carrier status |
| 15 | After handoff | Tracking worker updates actual carrier status, not invented states | T – isolated tests; live future status transitions need E2E |
| 16 | After handoff | Automatic 3–4 / 5–6 / 7+ days and actual returning queue | T – 2669b96 live UI, 390 fixture and DB tests pass, real overdue case not present |
| 17 | Chat staff | Open exact prior conversation, prepare status-appropriate reminder | T – synthetic deep link/copy success; no real reminder sent |
| 18 | Alerts | Durable staff push + customer reminder automation with dedupe and permitted Meta/WA messaging | P – existing general notification infrastructure is not this new workflow |
| 19 | Returns | Physical receive/inspect sellable-damaged-lost with scoped stock movements | T – disposable DB/fixture QA; no unverified automatic restock |
| 20 | Carrier exceptions | Carrier-confirmed cancel/change branch/return action | B – exact provider mutation/response and allowed states not captured. Manual read-only route confirmation is implemented; not a provider branch mutation |
| 21 | Redirect/split | Preserve original tracking, link replacement parcel(s) with new recipient/destination | T – one original, two verified fixture child links retained after Web reload, real history picker and original read-only screen verified; actual split event not yet performed |
| 22 | Redirect/split | Quantity allocation, partial original line closure, new buyer sale linkage, carrier custody | P (partial) – quantity conservation/over-allocation guarded, but partial original line closure, new buyer sale linkage and carrier custody remain |
| 23 | Cash & expenses | Cash/expenses, COD deductions, general expenses, product costs | T – 3c6310d deployed and synthetic arithmetic verified; no live financial records created |
| 24 | Financial sync | Direct provider per-tracking actual freight/fee/COD payout batch and details | B – wallet and settlement UI observed, exact GraphQL contract missing |
| 25 | Financial sync | Merchant-funded COD advance/outflow/return distinguished from customer-origin COD | T – merchant-funded advance ledger, actual evidence required, recovery excluded from customer revenue; isolated DB QA, no real posting |
| 26 | Financial sync | Reconcile mixed carrier batch customer+advance+external against bank net, unresolved separately | T – mixed customer/advance/external bank reconciliation, exact reference/amount, unresolved blocked; isolated DB QA; actual payout contract still missing |
| 27 | Owner reports | Real P&L and cash flow by channel, ad account, carrier/zone and period | T – existing separate report/cash logic, actual completeness depends on items 4/24–26 |
| 28 | Release | Full real-world owner/packer/chat acceptance, physical notifications, print, returns, funds sync | P – no blanket completion claim |

Counts: **8 V, 13 T, 3 B, 4 P = 28** (one of the four pending is partially implemented). Do not confuse with 42/42 automated gates or 48 whole-system acceptance points.

## Implementation order
1. Freeze common definitions, current carrier identity/state contracts and view-only history; keep proven current paths deployed. Collect actual pricing, settlement/detail, branch/cancel provider payloads in one authorized read-only capture (no token/passwords; no guessed API).
2. Finish employee flow: actual status/counters, 3/5/7 queue, reliable staff notification, chat reminder, approved messaging and no duplicates; do not mark sent/returned from a clock alone.
3. Implement parcel lineage and split/redirect custody and product allocations; never overwrite original tracking, stock or sale. Then implement verified cancellation/branch changes based on actual provider response; integrate physical return inspection.
4. Implement merchant advance clearing and heterogeneous settlement data, provider auto-import, exact bank reconciliation, and expense source mapping. External ordinary history remains outside Packdee sales. Unknown money is unresolved, not revenue.
5. Connect real profit/zone/carrier/ads dashboards, only classify reconciled revenue; verify full workflow for roles and devices, then deploy QA-passed batches.
6. Extend the same core to additional carriers after each actual authorized API contract is verified.

## Role-specific view
Owner: actual revenue/expense/advance outstanding/fees, aging and returns, exceptions, reconciled profit; cannot see guessed financial totals.
Packer: ordered products/variants/quantities, print labels, dispatch collection and physical returns only; not finance.
Chat operator: queue of customers needing pickup/status follow-up, correct conversation and new official tracking, status-appropriate message; not inventory/accounting operations.
Warehouse scope/RBAC applies on backend and UI. Use automatic values and existing source data; only ask staff to resolve uncertain exceptions.

Latest 2669b96 exact frontend + backend deployed (42/42 automated gates; live 0 overdue and history preserved). This does not mean 28 shipping checkpoints are all production accepted. Next scope is design/implementation of split/redispatch and mixed COD according to the user's latest direction; see CARRIER_REDISPATCH_AND_COD.md.

### Web acceptance 18:18 ICT
- Release 75e6890 deployed exact frontend/backend, 42/42 automated checks. Actual original 8263654208485 still awaits carrier acceptance. Real picker shows 2,029 external-only and 1 linked bill; never create retroactive sales from these.
- Local browser fixture at desktop and 390px showed two child tracking records retained after reload, two shirt units allocated and one belt remaining. Real child/custody/settlement mutations not executed.
- Found same-branch omitted address falsely presented as route change; d33206f fixes with preserved known address and explicit missing evidence (42/42 gate passed). Live verification pending backend release.
