import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const source=readFileSync(new URL('../utils/ad-battle-evidence.ts',import.meta.url),'utf8')
const exports={}
new Function('exports',ts.transpile(source,{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(exports)
const {metric,purchaseCount,total,dailyEvidence,eligibleBuyer,csvCell}=exports
assert.equal(metric(undefined),null);assert.equal(metric(0),0)
assert.equal(purchaseCount({results:{type:'messages',value:42}}),null)
assert.equal(purchaseCount({purchasesCount:0}),0)
assert.equal(total([10,null]),null);assert.equal(total([10,0]),10)
const a={trend:[{date:'2027-01-01',spend:12,results:9}]},b={trend:[{date:'2027-01-01',spend:3,purchasesCount:0}]}
assert.deepEqual(dailyEvidence([a,b],'2027-01-01','2027-01-02'),[{date:'2027-01-01',spend:15,purchases:null}])
assert.deepEqual(dailyEvidence([a,{}],'2027-01-01','2027-01-02'),[])
const base={id:'o',adAccount:'act_123',adId:'a',verifiedAd:'a',paymentStatus:'paid',fulfillmentStatus:'delivered',items:[{productId:'p'}]}
assert.equal(eligibleBuyer(base,'123','p',new Set(['a']),'ad'),true)
for(const o of [{...base,adAccount:'act_456'},{...base,verifiedAd:undefined},{...base,verifiedAd:'mismatch'},{...base,paymentStatus:'unpaid'},{...base,fulfillmentStatus:'returned'},{...base,items:[{productId:'other'}]}])assert.equal(eligibleBuyer(o,'123','p',new Set(['a']),'ad'),false)
assert.equal(eligibleBuyer(base,'123','p',new Set(['b']),'ad'),false)
assert.equal(eligibleBuyer(base,'123','p',new Set(['a']),'adset'),false)
assert.equal(csvCell('=1+1'),'"\'=1+1"')
const page=readFileSync(new URL('../pages/ads-battle.vue',import.meta.url),'utf8')
assert.ok(!page.includes('22000')&&!page.includes('Real Customer 1')&&!page.includes('targetBudgetItem')&&!page.includes("method: 'PATCH'"))
console.log('PASS evidence-only ad comparisons, exact buyer matching, no fabricated chart or export data')
const manager=readFileSync(new URL('../pages/ads.vue',import.meta.url),'utf8')
const intelligence=readFileSync(new URL('../pages/ads-intelligence.vue',import.meta.url),'utf8')
const finance=readFileSync(new URL('../pages/orders/ad-profit.vue',import.meta.url),'utf8')
const shared=readFileSync(new URL('../components/app/AppAdProfitReport.vue',import.meta.url),'utf8')
assert.ok(!manager.includes('useAdVat')&&!manager.includes('vatComputation'))
assert.ok(intelligence.includes('AppAdProfitReport')&&finance.includes('AppAdProfitReport'))
assert.ok(shared.includes('/api/proxy/api/v1/orders/ad-profit')&&shared.includes("can('settings:update')")&&shared.includes('AppFinanceAdSpend'))
assert.ok(!intelligence.includes('performance-analysis'))
console.log('PASS shared financial attribution and no fabricated VAT in Ads Manager')
