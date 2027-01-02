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

const report=readFileSync(new URL('../components/AppCarrierFinanceReport.vue',import.meta.url),'utf8')
const dash=readFileSync(new URL('../components/AppFinanceDashboard.vue',import.meta.url),'utf8')
assert.doesNotMatch(report,/@click="load\(true\)"/)
assert.match(report,/props.refreshKey/)
assert.match(report,/onMounted\(\(\)=>\{if\(props.autoLoad\)void load\(true\)/)
assert.match(report,/Date.now\(\)-lastDetailAttempt>=300000/)
assert.match(report,/summaryOnly:!details/)
assert.match(report,/detailSnapshot.value.report,data.value.cod|detailSnapshot.value.report,detailSnapshot.value.cod/)
assert.match(report,/class="carrier-date-range"[^>]*>\{\{data.from\}\} – \{\{data.through\}\}/)
assert.match(dash,/:refresh-key="props.period"/)
console.log('PASS single global period search, live summary and timed detail refresh, source range visible')

const chart={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/finance-chart.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2020}))(chart)
assert.equal(chart.financeChartMax([{value:0},{value:983000},{value:10772212},{value:null},{value:NaN}]),10772212)
assert.equal(chart.financeBarWidth(220000,652000),'33.74233128834356%')
assert.equal(chart.financeBarWidth(0,652000),'0%')
assert.equal(chart.financeBarWidth(null,652000),'0%')
assert.equal(chart.financeBarWidth(-10,10),'100%')
assert.match(dash,/v-if="valid\(row.value\)" class="chart-fill"/)
assert.match(dash,/money\(row.value\)/)
assert.match(dash,/currency.value==='LAK'\?adEstimate.value:null/)
assert.match(dash,/<details class="report-disclosure"/)
console.log('PASS real amount charts, missing data distinguished, currency scope and progressive disclosure')
