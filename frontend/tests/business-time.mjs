import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { execFileSync } from 'node:child_process'
import ts from 'typescript'
const source=ts.transpile(readFileSync(new URL('../utils/business-time.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS})
const js=source+`
const t='2026-12-30T19:00:00Z'
const result=[
exports.formatBusinessDateTime(t),
exports.formatBusinessDate(t),
exports.formatBusinessTime(t),
exports.businessDateKey(t),
exports.businessDateKey('2026-12-31T16:59:59Z'),
exports.businessDateKey('2026-12-31T17:00:00Z'),
exports.formatBusinessDate('2026-12-31'),
exports.formatBusinessDateTime('2026-12-31T02:00:00+07:00'),
exports.formatBusinessDateTime('2026-12-31T02:00:00'),
exports.formatBusinessDate('2026-02-30'),
exports.formatBusinessDateTime(null)]
console.log(JSON.stringify(result))
`
const expected=['31/12/2026, 02:00','31/12/2026','02:00','2026-12-31','2026-12-31','2027-01-01','31/12/2026','31/12/2026, 02:00','—','—','—']
for(const TZ of ['UTC','Asia/Vientiane','America/Los_Angeles','Asia/Tokyo']){
 const result=JSON.parse(execFileSync(process.execPath,['-e',js],{env:{...process.env,TZ},encoding:'utf8'}))
 assert.deepEqual(result,expected,TZ)
}
const orderSource=readFileSync(new URL('../pages/orders/index.vue',import.meta.url),'utf8')
assert.match(orderSource,/formatBusinessDateTime\(iso\)/)
console.log('PASS commerce dates are consistent in SSR/device timezones and ICT year boundary')

const mod={exports:{}};
new Function('exports',source)(mod.exports);
const {reportDateRange}=mod.exports
assert.deepEqual(reportDateRange({from:'2026-12-26',through:'2027-01-01'},'2027-01-01'),{from:'2026-12-26',through:'2027-01-01'})
assert.deepEqual(reportDateRange({from:'2026-02-30',through:'2028-01-01'},'2027-01-01'),{from:'2027-01-01',through:'2027-01-01'})
assert.deepEqual(reportDateRange({from:'2027-01-01',through:'2026-12-30'},'2027-01-01'),{from:'2026-12-30',through:'2026-12-30'})
console.log('PASS valid report date URL restoration and invalid date rejection')

const {reportDateParam}=mod.exports
for(const date of ['',null,'2027-01-02','2026-02-30','not-a-date'])assert.equal(reportDateParam(date,'','2027-01-01'),'')
assert.equal(reportDateParam('2026-12-31','','2027-01-01'),'2026-12-31')
const finance=readFileSync(new URL('../pages/orders/finance.vue',import.meta.url),'utf8')
assert.match(finance,/!priorClose.value&&closePreviewReady.value/)
assert.match(finance,/!closeConfirm.value\|\|!closeAllowed.value/)
assert.match(finance,/ledgerReady.value&&!busy.value&&!dateClosed.value&&validDate\(date.value\)/)
assert.match(finance,/ledgerReady.value=false;overview.value=undefined;orders.value=\[\];closes.value=\[\]/)
assert.match(finance,/result.from!==period.from\|\|result.through!==period.through/)
assert.match(finance,/data-testid="close-preview"/)
console.log('PASS cash close requires a valid selected date, fresh exact-month preview and no prior close; records and exports are blocked on failed ledger reads')

const helpers={}
new Function('exports',source)(helpers)
assert.equal(helpers.dashboardPreset({from:'2026-12-27',through:'2027-01-02',preset:'week'},'2027-01-02'),'week')
assert.equal(helpers.dashboardPreset({from:'2027-01-01',through:'2027-01-02'},'2027-01-02'),'month')
assert.equal(helpers.dashboardPreset({from:'2027-01-01',through:'2027-01-01',preset:'today'},'2027-01-02'),'custom')
assert.equal(helpers.dashboardPreset({from:'2027-01-01',through:'2027-01-01',preset:'today'},'2027-01-01'),'today')
assert.equal(helpers.dashboardPreset({from:'2027-02-30',through:'2027-02-30'},'2027-01-02'),'month')
console.log('PASS dashboard period route restores real ICT dates and explicit preset')

assert.match(finance,/const exportReady=computed\(\(\)=>ledgerReady.value&&!busy.value&&validPeriod.value&&appliedPeriod.value\?\.from===from.value/)
assert.match(finance,/version!==seq\|\|period.from!==from.value\|\|period.through!==through.value/)
assert.match(finance,/el.download='packdee-cash-'\+period.from\+'-'\+period.through/)
console.log('PASS cash CSV uses applied period and suppresses stale downloads')

assert.deepEqual(mod.exports.completedMonthPeriod('2024-02','2024-03-01'),{from:'2024-02-01',through:'2024-02-29'})
assert.deepEqual(mod.exports.completedMonthPeriod('2026-12','2027-01-01'),{from:'2026-12-01',through:'2026-12-31'})
assert.equal(mod.exports.completedMonthPeriod('2027-01','2027-01-31'),null)
assert.equal(mod.exports.completedMonthPeriod('2026-13','2027-01-01'),null)
assert.equal(mod.exports.previousBusinessMonth('2027-01-01'),'2026-12')
assert.equal(mod.exports.cashPeriodContains('2026-12','2026-12-31'),true)
assert.equal(mod.exports.cashPeriodContains('2026-12','2027-01-01'),false)
assert.equal(mod.exports.cashPeriodContains('2026-12-15','2026-12-16'),false)
assert.match(finance,/type="month"/)
console.log('PASS complete ICT months, leap year, monthly lock and legacy day history')
