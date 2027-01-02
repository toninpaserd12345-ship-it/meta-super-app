import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/carrier-status.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {carrierStatusKey,carrierStatusLabels}=exports
const base={deliveryCourier:'Anousith Express',carrierSyncState:'synced',fulfillmentStatus:'confirmed',carrierTrackingStatus:'REQUESTED',dispatchHandoffAt:'2027-01-01T09:00:00Z'}
assert.equal(carrierStatusKey(base),'REQUESTED')
assert.equal(carrierStatusKey({...base,carrierTrackingStatus:'ORIGIN_BRANCH_RECEIVED_FORWARD'}),'ORIGIN_BRANCH_RECEIVED_FORWARD')
assert.equal(carrierStatusKey({...base,carrierTrackingStatus:''}),'')
assert.equal(carrierStatusKey({...base,carrierSyncState:'accepted'}),'')
assert.equal(carrierStatusKey({...base,deliveryCourier:'HAL Logistics'}),'')
assert.equal(carrierStatusKey({...base,carrierTrackingStatus:'COMPLETED',fulfillmentStatus:'delivered',carrierRegistryState:'review'}),'COMPLETION_REVIEW')
assert.equal(carrierStatusKey({...base,carrierTrackingStatus:'COMPLETED',fulfillmentStatus:'delivered',carrierRegistryState:'delivered'}),'COMPLETED')
assert.equal(carrierStatusKey({...base,carrierTrackingStatus:'COMPLETED',fulfillmentStatus:'returned',carrierRegistryState:'returning'}),'RETURN_COMPLETED')
assert.ok(carrierStatusLabels.TRANSIT_TO_DEST_BRANCH)
const page=readFileSync(new URL('../pages/orders/index.vue',import.meta.url),'utf8')
assert.match(page,/data-testid="actual-carrier-status"/)
assert.match(page,/Courier collected/)
assert.match(page,/en:'Sent'/)
console.log('PASS carrier states remain independently sourced, unknown status is not invented, local handoff only and manual courier sent')
