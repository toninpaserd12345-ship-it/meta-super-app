# Packdee API and business logic audit

December 24, 2026. Scope includes the legacy Vue frontend, Packdee V2, the shared Nitro proxy and the Go API. No production records, ads or customer messages were changed.

The [source inventory](PACKDEE_API_INVENTORY.md) indexes 97 Go route registrations, 182 frontend API references and 30 backend service and repository files. Dynamic URL assembly and transitive handler calls still require manual tracing.

## Corrections

| Area | Correction |
| --- | --- |
| Order status | Legacy order edit now sends PUT to the existing Go route. |
| Ads budget | Ads Battle uses the registered budget path and request schema. An ad requires a resolved ad set ID before changing its budget. |
| Order associations | Warehouse and lead queries include the active workspace. Lead attribution for CAPI uses the same workspace scope. |
| Order stock | Creation locks the product row and rolls back on unexpected warehouse-stock lookup errors. Cancellation locks the order, restores stock with SQL increments and rolls back when restoration writes fail. |
| Purchase reporting | The order's sent flag now depends on the order CAPI submission succeeding. The order UI no longer claims delivery immediately after creation. |
| WhatsApp | Messages with provider IDs use the persistent event claim and an in-memory fallback. A replay beyond the reply cooldown no longer sends again. Only the worker holding a reservation releases it. |

## Coverage and results

| Feature or surface | Result | Evidence and bounds |
| --- | --- | --- |
| Go package suite | PASS | 98 tests and subtests passed across six packages. Six other packages had no tests. |
| WhatsApp v23.0 webhook replay | PASS | Signed synthetic events exercised the connector and a fake HTTP sender. Replay caused no extra send and a new message ID sent a second reply. Database persistence was not exercised. |
| Messenger automation and reply templates | PASS | Existing fake-transport tests cover comment replies, unlock and replay, echoes, ad referral priority, unlinked targets and reply-set commands. |
| Automation and reply use cases | PASS | Existing tests cover workspace scope, conflicts on reactivation, mixed targets, validation, reply codes and media normalization. |
| Nitro auth and proxy | PASS | Synthetic smoke test exercises login, sessions, workspace switching, membership rejection, forwarded tenant headers and write-error propagation. |
| Legacy and V2 Vue types | PASS | Separate generated Nuxt definitions used for each project. |
| PostgreSQL integration | NOT TESTED | Initialization failed because the sandbox denied shared-memory allocation. Rollback, concurrent cancellation, receipt reconciliation and persistent webhook deduplication remain unverified. |
| Browser E2E | NOT TESTED | The sandbox rejected loopback socket binding. Checkout, permissions, CRUD and filters remain unverified in a browser. |
| Live Meta configuration | NOT TESTED | Deployed API versions, App Review grants and provider acceptance were not exercised. |
| Remaining routes | NOT TESTED | Complete UI-to-database coverage, response and error schemas, filters and pagination remain open for product and warehouse CRUD, leads and chat, billing, admin, uploads, onboarding, reporting and additional Meta operations. |

## Open findings

- Meta lists Graph API v23.0 through October 8, 2027 and Marketing API v23.0 through June 9, 2026. Ads discovery, insights and mutations still need a supported-version acceptance test on a synthetic ad account. [Meta version table](https://developers.facebook.com/docs/graph-api/changelog/versions/)
- Messenger scope declarations match the documented Page webhook requirements. The connector uses the RESPONSE messaging type. App grants and the 24-hour standard window remain live integration checks. [Page webhooks](https://developers.facebook.com/docs/graph-api/webhooks/getting-started/webhooks-for-pages/) · [Messenger messaging](https://developers.facebook.com/docs/messenger-platform/send-messages/)
- Webhook deduplication does not establish delivery after a crash or provider error. Durable retries for partial reply sets and enforcement of the WhatsApp customer service window on manual sends remain unverified. [Webhook retry guidance](https://developers.facebook.com/docs/graph-api/webhooks/getting-started/) · [WhatsApp template guidance](https://aws.amazon.com/blogs/messaging-and-targeting/send-whatsapp-business-messages-with-aws-end-user-messaging-social/)
- Order numbers are derived from a count read before insertion. Parallel creation, retries after an ambiguous response and stock effects when reopening cancelled orders need database-backed acceptance tests.
- Lead status changes and order creation can both trigger Purchase reporting with a lead-based event ID. Repeated orders from one lead and reconciliation of an already-sent event remain unverified.
