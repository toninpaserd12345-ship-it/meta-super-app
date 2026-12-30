# Shipping / carrier adapters

Packdee order is the source of truth. Shipping is a separate fulfillment operation, not another sale. Stock is deducted only by order creation; carrier booking must not alter payment, order total, COD settlement or stock.

## Flow
1. Chat or Orders creates one Packdee order and opens shipment preparation using the saved recipient, product, selected carrier and branch/category. Editing the shipment draft is local only.
2. The operator explicitly reviews and presses Save & sync. The browser sends only the workspace, order ID and confirmation to `POST /api/shipping/:id`.
3. The Nuxt server validates the active workspace and orders:update claim; the Go endpoint `POST /api/v1/orders/:id/shipment/book` resolves the carrier from the workspace-scoped saved order, not client input.
4. The carrier registry (`ShipmentBookings` / `ShipmentBookingAdapter`) routes to the appropriate adapter. Anousith Express is the first registered adapter. Other carriers continue their existing manual workflow until their actual API contract is confirmed. To add a carrier, register a new adapter; keep the same order API and status model.
5. Persist a reservation before any non-idempotent carrier write. A confirmed provider parcel ID is accepted; an exact matching tracking ID is synced. Ambiguous outcomes and crashes must not be blindly resubmitted. Check-only never submits. Local cancellation and deletion cannot silently discard an existing carrier submission.

## Anousith domestic branch-pickup adapter
The actual public web form uses the following GraphQL operation:
```graphql
mutation CreateItemV2($data: ItemV2Input!) {
  createItemV2(data: $data) { _id }
}
```
Use a connected workspace's server-side encrypted session, raw Authorization token, exact original wire document and carrier customer ID. Map origin/destination provinces and branches from the directory, parcel category, recipient/phone, shipping fee status and COD from the order. Custom category 46 uses combined dimensions (40–350 cm) and weight (1–80 kg rounded up); fixed categories use the provider's category title/price and zero custom measurements. Custom quote mirrors the observed web calculation and is only a reference; actual measured fee remains separate.
The mutation returns an ID, not necessarily a tracking number. The adapter matches that exact ID in the merchant's requested parcels and leaves confirmed order fulfillment unchanged until the normal tracking workflow verifies a later carrier status.

## Limits
An earlier explicitly authorized single production QA parcel returned an exact parcel and tracking ID and official bill; current new release has not been deployed or retested in production. Do not duplicate that shipment. Domestic branch pickup supported first; door delivery, Thailand–Laos, provider-side cancellation, COD settlement and automatic resolution of a lost provider response require their own verified contracts. If a provider write result is ambiguous, reconcile through the carrier before proceeding; do not retry the write. Add synthetic adapter tests alongside each provider.

## Provider-specific UX and data
The generic `ShipmentPreparation` accepts only the saved order, not any provider's individual fields. UI capability registry `shipping-providers.ts` selects the carrier form. Anousith has its own component and typed draft (origin/destination branches, category, measured size, fee payer). Future providers should add a dedicated component and independently validated typed draft or provider-owned persistence, instead of extending the Anousith form or forcing foreign carrier fields into its model. Reuse the common order identity, buyer, product, total, payment and COD data. Ask only for fields that selected carrier actually requires; manual carriers keep existing tracking workflow. One parcel per order is the initial scope.
The Anousith form remembers only the last successfully saved public origin branch ID per workspace on the device. Server-side directory validation still applies; this preference does not share financial, login, or customer data between workspaces.

2026-12-31: read-only official Anousith COD Web shows total, transferred, pending transfer, unconfirmed and currency/date-range breakdown. Exact transfer batch GraphQL query, line deductions, status and bank remittance evidence contracts not supplied. Existing facebook_order_api source confirms login and ItemsFinalCustomers, not remittance batches. Do not infer a private API from UI labels; maintain manual owner-confirmed reconciliation until approved contract is available.
