import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/carrier-forecast.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2020}))(exports)
const {carrierForecastFee,forecastFreight}=exports
assert.equal(carrierForecastFee({originFeeKip:350000,destinationFeeKip:573000}),923000)
assert.equal(carrierForecastFee({originFeeKip:0,destinationFeeKip:0}),0)
for(const v of [null,undefined,-1,NaN,1.2,'9000']) assert.equal(carrierForecastFee({originFeeKip:100,destinationFeeKip:v}),null)
const local={shipping:13000,anousithShipping:8000,returnFreight:4000,anousithReturnFreight:3000,redispatchFreight:9000}
assert.deepEqual(forecastFreight('LAK',local,923000),{carrier:923000,other:5000,returnFreight:1000,redispatch:0,total:929000})
assert.equal(forecastFreight('LAK',local,null),null)
assert.equal(forecastFreight('LAK',{...local,anousithShipping:undefined},923000),null)
assert.equal(forecastFreight('THB',local,null).total,26000)
assert.equal(local.shipping,13000)
console.log('PASS forecast direct carrier API total, unknown not zero, no duplicate parcel/redispatch charges, other currency unchanged')
