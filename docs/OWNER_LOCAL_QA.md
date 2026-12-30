# Local synthetic Web QA evidence (2026-12-31 ICT)

Separate from the 9 earlier **production** Web checkpoints. Fresh isolated PostgreSQL and real Nuxt/Go app on localhost, synthetic account/data, no live provider tokens. Not a production release or external settlement proof.

- Fresh clean DB login: fixed seed plans before admin; Owner lands on owner overview with current capital and money first.
- Product QA-SHIRT-01: four variants Black/M, Black/L, White/M, White/L; initial received stock 6 (3/2/1/0).
- POS cash: two different SKUs, subtotal 200000, discount 10000, total 190000 LAK, tender 200000, change 10000, stock 6→4; exact receipt and cash ledger shown after reload.
- Expense 15000; return inspection restocked Black/M 1, damaged White/M not restocked; stock 4→5. Recorded refund 190000, net cash −15000.
- Supplier PO 4 units at 40000, freight 8000, duty 2000, discount 10000 = 160000, received 2 units = 80000 landed cost, paid 50000, payable 110000. Owner shows known stock value 80000, payable 110000, missing costs clearly identified.
- Other carrier HAL manual order: product 100000 + 5000 shipping = 105000 COD; delivered still outstanding. Two partial remittance batches: 60000 gross −6000 freight −1000 fee = 53000; 45000 gross −1000 fee = 44000; net 97000, remaining 0. Exact normalized phone finds order.
- Warehouse transfer one White/L to QA Branch, cost 40000 per warehouse, combined 80000 conserved.
- Real synthetic cashier login limited to QA Branch; only its available variant selectable, other warehouse stock disabled; recorded transfer bank reference QA-CASHIER-BANK-01, receipt 100000, stock 1→0, only own receipt visible, finance route denied 403.
- Owner cash direct 290000, COD net 97000, refund 190000, expenses 65000, net 132000. Daily close exact; post-close expense rejected. Future cashier commission 5% did not retroactively alter prior receipts; role/order/commission audit visible.
- Profit statement reconciles known COGS 130000, recovered 45000, freight 6000, fee 2000, overhead 15000, inventory payment 50000. Withholds final profit when costs/ads/day incomplete. Updated code treats store pickup/no carrier fee as known zero.
- 390px viewport: 13 screens no horizontal overflow. 360px: owner, finance, procurement, carrier inbox, customer insights, profit, ad profit, auto replies no horizontal overflow. OS push/sound permissions on physical device remain unverified.
- Synthetic PostgreSQL dump and separate restore: matching order 3, money 5, PO 1, COD 2, stock rows 2, daily close 1. Production restore/encryption drill not run.
- Latest full compiled preview: private synthetic PDF attached from the actual file picker to the purchase order, file row visible. Re-selecting the identical file initially failed to trigger the native change event; fixed by resetting the input after capture. DB regression proves same-PO dedup, shared blob with a different PO, exact download, workspace isolation, file size and MIME guard.
- Warehouse edit through real UI persisted HAL Logistics after reload; warehouse count remained two (no duplicate). Exact normalized +856 phone query returned one delivered/settled synthetic order and 97000 LAK actual net receipts, no invented carrier history.
- Final compiled UI: selecting and uploading the same synthetic PDF twice succeeds; one identical attachment row remains. Pending insight exports UI recheck, physical notification permission, external provider inbox and automatic remittance/other carrier integration.

Full isolated automated release gate after the file picker fix: PASS backend PostgreSQL tests/vet, frontend TypeScript, proxy, SKU cart, manual order, auto reply, shipment review, mobile viewport, chat sound, order push service worker, chat media, Node build, Facebook session, Anousith screen, Cloudflare build and diff check. No live external writes.

### Draft stock reservation (04:29–04:32 local, synthetic Web)
- Main warehouse Black/M available 2. Manual Order selected both items, Next displayed a 15-minute hold. Separate actual POS browser showed Black/M available 0 and disabled; other SKUs remained selectable. Existing order count stayed 3.
- Edit items released the draft; refreshed POS showed Black/M 2 enabled. Reduced quantity to 1, reserved again, confirmed manual HAL COD order ORD-20261231-90224BBF-9CAC (synthetic, no carrier booking or external message). Actual orders 3→4, Black/M available 2→1. Local PostgreSQL: exactly one released hold for 2 units and one consumed hold for 1 unit linked to one order.
- Full PostgreSQL integration covers simultaneous holds (one succeeds), no draft sale/COGS/physical movement, tenant/actor guard, quantity mismatch, stock adjustment conflict, release, expiry, atomic conversion and request replay. Frontend tests prove lost-response retry with identical key, release retry, fresh hold and available stock precedence in POS/cart. Full build, Cloudflare build and test gate PASS after latest changes.
- This upgrades 5.3 to implementation candidate with local Web evidence; production remains unchanged.
