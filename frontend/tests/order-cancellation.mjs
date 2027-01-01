import assert from 'node:assert/strict'
import fs from 'node:fs'
import ts from 'typescript'
const exports={}
Function('exports',ts.transpileModule(fs.readFileSync(new URL('../utils/order-cancellation.ts',import.meta.url),'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS}}).outputText)(exports)
const {cancellationBlock}=exports
const eligible={fulfillmentStatus:'confirmed',deliveryCourier:'Own Delivery'}
assert.equal(cancellationBlock(eligible,true),undefined)
assert.equal(cancellationBlock({...eligible,packedAt:'2027-01-01'},true),undefined)
assert.equal(cancellationBlock(eligible,false),'permission')
for(const order of [{dispatchHandoffAt:'date'},{fulfillmentStatus:'shipping'},{fulfillmentStatus:'delivered'},{carrierOriginReceivedAt:'date'}])assert.equal(cancellationBlock({...eligible,...order},true),'handoff')
for(const order of [{carrierSyncState:'submitting'},{carrierSubmittedAt:'date'},{carrierParcelId:'id'},{deliveryTracking:'8260'}])assert.equal(cancellationBlock({...eligible,...order},true),'carrier')
for(const order of [{codMerchantAdvanceLak:1},{codRecordedGrossLak:1},{codRecordedNetLak:1}])assert.equal(cancellationBlock({...eligible,...order},true),'cod')
assert.equal(cancellationBlock({...eligible,fulfillmentStatus:'cancelled'},true),'terminal')
console.log('PASS cancellation eligibility: scope, handoff, carrier evidence, COD, terminal')
