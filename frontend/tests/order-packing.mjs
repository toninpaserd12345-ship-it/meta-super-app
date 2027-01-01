import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const load=(name,require=()=>{throw Error('unexpected import')})=>{const exports={};new Function('exports','require',ts.transpile(readFileSync(new URL('../utils/'+name+'.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports,require);return exports}
const time=load('business-time')
const {packingLane,matchesDispatchDate,scheduledDispatchDate}=load('order-packing',path=>{assert.equal(path,'./business-time');return time})
const order={fulfillmentStatus:'confirmed',paymentStatus:'unpaid',deliveryCourier:'Anousith Express',createdAt:'2026-12-31T18:00:00Z',carrierSyncState:'synced',carrierTrackingStatus:'REQUESTED'}
assert.equal(packingLane(order),'packing')
assert.equal(packingLane({...order,carrierTrackingStatus:'LOCKED'}),'packing')
assert.equal(packingLane({...order,packedAt:'2027-01-01T01:00:00Z'}),'packed')
assert.equal(packingLane({...order,carrierTrackingStatus:'ORIGIN_BRANCH_RECEIVED_FORWARD'}),'handedOff')
assert.equal(packingLane({...order,carrierTrackingStatus:'ORIGIN_BRANCH_RECEIVED_FORWARD',carrierSyncState:'accepted'}),'packing')
assert.equal(packingLane({...order,fulfillmentStatus:'cancelled'}),null)
assert.equal(packingLane({...order,deliveryCourier:'Own Delivery',dispatchHandoffAt:'2027-01-01T02:00:00Z'}),'handedOff')
assert.equal(scheduledDispatchDate(order),'2027-01-01')
assert.equal(matchesDispatchDate({...order,dispatchDate:'2026-12-31'},'2027-01-01','2027-01-01'),true)
assert.equal(matchesDispatchDate({...order,dispatchDate:'2027-01-02'},'2027-01-01','2027-01-01'),false)
assert.equal(matchesDispatchDate({...order,dispatchDate:'2026-12-31',carrierTrackingStatus:'COMPLETED'},'2027-01-01','2027-01-01'),false)
console.log('PASS: packing independent from provider booking, actual acceptance, dispatch date and exceptions')
