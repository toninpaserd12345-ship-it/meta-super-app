import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
const page=readFileSync(new URL('../pages/orders/owner-overview.vue',import.meta.url),'utf8')
const shop=page.slice(page.indexOf('data-testid="daily-dispatch"'),page.indexOf('data-testid="carrier-current"'))
const carrier=page.slice(page.indexOf('data-testid="carrier-current"'),page.indexOf('class="owner-note owner-period"'))
for(const key of ['newOrders','packedToday','sentToday','pickupToday','awaitPacking','packedAwaitingHandoff'])assert.match(shop,new RegExp('dailyDispatch\\.'+key))
for(const key of ['carrierAwaiting','carrierOrigin','carrierTransit','carrierDestination','carrierDelivered','carrierReturning'])assert.match(carrier,new RegExp('dailyDispatch\\.'+key))
assert.doesNotMatch(shop,/carrierDelivered/)
assert.doesNotMatch(carrier,/sentToday/)
assert.match(carrier,/not daily event counts/)
console.log('PASS dashboard separates current actual carrier snapshot and dated shop dispatch counts')
