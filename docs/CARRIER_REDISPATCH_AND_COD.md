# Carrier redispatch and mixed COD reconciliation

## Owner requirement (2027-01-01)
A carrier may manually re-key a returned Packdee parcel, redirect it to a different receiver, or unpack a two-item parcel and create two new tracking numbers. A merchant may pay COD to the carrier first, and the carrier may include that money's return in its usual aggregate COD payout. The bank deposit must reconcile exactly without inflating customer revenue.

## Operational invariants
- Keep sales orders, carrier parcels and financial transactions separate. The original tracking is immutable; replacement tracking numbers are linked as new parcels with a parent/original parcel, never by replacing the old tracking or adopting a carrier-only bill as a sale.
- Ordinary external carrier bills remain view-only, excluded from Packdee revenue/stock. Only the specific replacement lineage of a confirmed Packdee-created original may be associated under a scoped workflow.
- A child parcel may carry one or more original order-item quantities. Across active children, allocations cannot exceed the original item quantity. A child cannot belong to two roots. Two destination addresses imply two child parcels, not two copies of an entire order.
- Initially, tracking association is evidence only. Do not mark an order delivered, cancel, deduct/replenish stock, create a sale, or generate customer messages from association alone. Show the exact carrier state for each parcel and preserve the original state/history.
- If an unsold item is rerouted to a new buyer, close the original **affected line**, link a new real sales line only when one exists, and transfer custody evidence rather than return to stock. A shipment that remains in carrier custody has not physically returned to shop. Recovered COGS only when supported by actual inventory disposition. Keep already delivered lines unchanged.
- Original cancellation/return resolution is an explicit workflow after carrier evidence and any partial sale/financial reconciliation. Do not mark carrier cancellation merely from local changes.
- Carrier-derived recipient and destination branch are populated from exact tracking snapshot; do not ask staff to retype them. A documented provider parent reference is the preferred automatic match; if absent, require one exact new tracking selection and quantity allocation. Do not infer lineage from phone/name/COD amount.

## Mixed settlement accounting
- One actual carrier payout can contain customer-funded COD, merchant-funded COD recovery, external-only funds, and unknown/unclassified funds. Keep raw carrier evidence and bank reference separate from Packdee ledgers.
- Categorize each provider settlement line by proven funding source. Bank net = sum(customer net + merchant advance return net + external-only net + unresolved net). Check each gross minus freight and fees equals its net; verify batch total with bank receipt.
- Customer-funded receipts affect order cash and sales reconciliation only against exact Packdee order/line or replacement allocation; merchant-funded recovery reduces a previously recorded advance, never customer revenue. Record outgoing merchant advance as a cash outflow and clearing balance, not as a purchase/expense unless supported as a nonrecoverable cost.
- If the merchant paid 200,000 and it returns as part of 500,000 bank net alongside 300,000 customer COD, bank net is 500,000 but customer receipts are 300,000; advance recovery 200,000. Do not add one on top of the other. Reconcile charge deductions separately; avoid charging freight twice in cash and profit.
- External-only payout amounts belong to shared bank reconciliation/reference, not Packdee sales or automatic stock movement.
- Unclassified lines, unequal bank deposits, duplicate references, insufficient advance balances, or unsupported currencies are unresolved, not settled. Never auto-post unknown funding source.

## Incremental implementation
1. Verify and capture actual carrier GraphQL contracts for settlement batch & per-tracking lines, COD payment source, and replacement relationships/cancellation/branch corrections. The current merchant activity contract supports actual tracking and several reported amounts, not proof of funding source or bank transfer.
2. Build parcel lineage and item allocation ledger: exact scoped original registry + new provider snapshot, unique child reference, idempotency, quantity conservation, immutable audit history. Attach existing consumer sale only when supported; no stock/payment side effects.
3. Build a settlement evidence model capable of heterogeneous entries. Reconcile exact bank net and funding source, with customer receipts separated from advance return, existing cash/profit reporting adjusted consistently. Never rewrite already-reconciled existing entries silently.
4. Role-specific UX: owner sees open advances, unresolved deposits and profit; packing staff sees original/child tracking and physical custody; chat staff sees actual new tracking and pickup/return status. Staff choose only exceptions and verified allocations, not repeated carrier fields.
5. QA with disposable PostgreSQL and Web 390px: 2 units split into two tracked parcels; duplicate/replayed child and over-allocation rejected; cross-tenant/merchant mismatch rejected; original bill remains; no duplicate stock/revenue; partial delivery not canceled; merchant-funded recovery mixed with actual customer COD; insufficient advance or unmatched bank amount prevents posting. No actual carrier booking/payment/customer test send without specific authorization.

## Implementation checkpoint (2027-01-01)
- Mixed COD arithmetic/source validation is implemented in `backend/internal/usecase/cod_mixed_validation.go`; isolated Go test passes. This is intentionally not wired into posting: no carrier evidence/authentication, advance ledger, atomic bank reference reconciliation, cash reporting or Web workflow yet. Do not deploy as a completed feature.
- QA approach: group compatible implementation work first, run the automated suite once per batch, fix failures, then perform targeted end-to-end Web checks on critical cash, stock and shipment paths before release.

## Integrated development batch (2027-01-01)
- Owner-only advance ledger and mixed bank receipt transaction, using exact returned original tracking, actual carrier snapshots for external lines, manual funding-source/payment evidence, unique references, and separate customer COD/advance/external totals. Cash statement, cash close and CSV preserve the distinction; unknown sources and unsupported amounts cannot post. Existing legacy batch customer net remains unchanged.
- Replacement tracking now shares the paced verified carrier tracking worker; original association status remains immutable; latest status is shown separately. No inferred sale or custody change.
- Actual web recheck: 27 summary bills (2026-12-02–2027-01-01); one transferred summary shows one parcel, carrier COD 290,000 LAK and separate 9,000 LAK parcel fee. A separate fee is not necessarily deducted from this bank transfer. Provider settlement/funding-source API and actual bank receipts still required for automated reconciliation; do not import these historical bills as Packdee sales.
- No real payment, settlement posting, parcel creation, or customer send was performed. QA uses disposable storage, and live web reads are genuine.
