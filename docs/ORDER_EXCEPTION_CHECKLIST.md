# Order and shipping exception backlog
Related: SHIPPING_WORKFLOW_CHECKLIST.md, CARRIER_REDISPATCH_AND_COD.md.
For each exception require detection, exact evidence, authorized resolution, idempotency and an auditable outcome. Do not change actual stock, status or finance solely on a timer.

| Area | Cases to cover |
|---|---|
| Before booking | Duplicate cross-channel request; stock/reservation race; color/size/quantity edits; cancellation after packing; wrong product/label; duplicate print; one sale multiple parcels and multiple sales one parcel; no pickup |
| In transit | Carrier unconfirmed handoff; wrong branch/person; lost/damaged/claim; address/phone change; delayed pickup; unreachable/refusal/partial receipt; reversed tracking; actual return/direct redispatch |
| Return and finance | Partial/missing/damaged return; merchant-funded COD recovery; payer mismatch; under/overpayment; duplicate transfer; fees/claim compensation; partial refund/exchange; resale of redirected item without duplicate stock |
| System | Ambiguous booking and retry, duplicate or replacement tracking, simultaneous staff edits, state regressions, carrier connection change, tenant and warehouse isolation |

Exception center should only surface items needing action. Owner: financial discrepancy/claims; packer: stock and physical custody; chat: customers and delivery changes. Automated reminders only use verified parcel state and authorized messaging channel, no blind re-send.
