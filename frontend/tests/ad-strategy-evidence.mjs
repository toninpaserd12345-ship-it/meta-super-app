import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const source=readFileSync(new URL('../utils/ad-strategy-evidence.ts',import.meta.url),'utf8')
const exports={}
new Function('exports',ts.transpile(source,{module:ts.ModuleKind.CommonJS}))(exports)
const {verifiedCatalogPrice,catalogGrossMargin,scopedAdKey,sameKnownCurrency}=exports
assert.equal(catalogGrossMargin({id:'x',salePrice:50000,currency:'LAK'}),null)
assert.equal(catalogGrossMargin({id:'x',salePrice:100000,cost:60000,currency:'LAK'}),40)
assert.equal(catalogGrossMargin({id:'x',salePrice:40000,cost:60000,currency:'LAK'}),-50)
assert.equal(catalogGrossMargin({id:'x',salePrice:100000,cost:60000,variants:'[{"price":90000},{"price":110000}]'}),33.33)
assert.equal(verifiedCatalogPrice({id:'x',salePrice:100000,variants:'malformed'}),null)
assert.equal(verifiedCatalogPrice({id:'x',salePrice:0}),null)
assert.equal(sameKnownCurrency('USD','LAK'),false)
assert.equal(sameKnownCurrency('lak','LAK'),true)
assert.equal(sameKnownCurrency(undefined,undefined),false)
assert.notEqual(scopedAdKey('strategy','a','actor','act'),scopedAdKey('strategy','b','actor','act'))
assert.notEqual(scopedAdKey('strategy','a','actor','act'),scopedAdKey('strategy','a','actor2','act'))
assert.notEqual(scopedAdKey('strategy','a','actor','act'),scopedAdKey('strategy','a','actor','act2'))
assert.equal(scopedAdKey('strategy',undefined,'actor','act'),null)
const ui=readFileSync(new URL('../pages/ads.vue',import.meta.url),'utf8')
const auto=ui.slice(ui.indexOf('async function runAutoPilot('),ui.indexOf('function addAutoPilotLog('))
assert.ok(!auto.includes('$fetch')&&!auto.includes('executeScaleItem')&&!auto.includes('executePauseItem'))
assert.ok(!ui.includes('22000')&&!ui.includes('productPrice * 620'))
console.log('PASS real catalog evidence, explicit currency, workspace/user/account scope, review-only auto suggestions')
const {verifiedBudgetTarget}=exports
const ad={entityType:'ad',entityId:'a',adSetId:'s',campaignId:'c',dailyBudget:1000,dailyBudgetOwnerType:'campaign',dailyBudgetOwnerId:'c'}
assert.deepEqual(verifiedBudgetTarget(ad,'USD'),{id:'c',type:'campaign',raw:1000,scale:100,amount:10})
assert.equal(verifiedBudgetTarget({...ad,dailyBudgetOwnerId:'wrong'},'USD'),null)
assert.equal(verifiedBudgetTarget({...ad,dailyBudgetOwnerId:undefined},'USD'),null)
assert.equal(verifiedBudgetTarget(ad,'UNKNOWN'),null)
assert.equal(verifiedBudgetTarget({...ad,dailyBudget:0},'LAK'),null)
assert.equal(verifiedBudgetTarget({...ad,dailyBudgetOwnerType:'ad',dailyBudgetOwnerId:'a'},'LAK'),null)
console.log('PASS explicit daily budget source, owner ID and currency')

assert.ok(ui.includes("from:report.dateStart,through:report.dateStop,currency:'LAK'"),'Finance link must preserve the actual loaded Ads report dates')
assert.ok(!ui.includes('Actual gross ad spend with auto VAT breakdown'),'guide must not imply guessed VAT is actual cost')
console.log('PASS native before-VAT reporting and exact Finance date scope')
