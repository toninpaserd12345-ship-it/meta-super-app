import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../config/navigation.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS}))(exports)
const {visibleNavigation,navigationActive}=exports
const paths=(claims)=>visibleNavigation(claim=>claims.includes(claim)).map(x=>x.to)
assert.deepEqual(paths([]),[])
assert.deepEqual(paths(['orders:create','orders:read']),['/orders','/pos','/warehouses','/orders/operations'])
assert.ok(paths(['pages:read']).includes('/warehouses'))
assert.ok(!paths(['pages:read']).includes('/leads'))
assert.ok(paths(['customers:read']).includes('/leads'))
assert.ok(!paths(['orders:read']).includes('/pos'))
assert.ok(!paths(['orders:read']).includes('/warehouses'))
assert.ok(paths(['orders:create']).includes('/warehouses'))
assert.equal(navigationActive('/','/orders/owner-overview'),true)
assert.equal(navigationActive('/orders','/orders/owner-overview'),false)
assert.equal(navigationActive('/orders','/orders/carrier-inbox'),true)
assert.equal(navigationActive('/orders','/orders/operations'),false)
assert.equal(navigationActive('/orders/operations','/orders/operations'),true)
assert.equal(navigationActive('/orders','/orders-archive'),false)
assert.ok(!paths(['analytics:read']).includes('/orders/finance'))
assert.ok(paths(['analytics:read','settings:update']).includes('/orders/finance'))
assert.ok(paths(['customers:read','orders:read']).includes('/orders/customers'))
assert.equal(navigationActive('/orders','/orders/finance'),false)
assert.equal(navigationActive('/orders/finance','/orders/cod-remittances'),true)
assert.equal(navigationActive('/warehouses','/orders/procurement'),true)
assert.equal(navigationActive('/orders/customers','/orders/customer-history'),true)
console.log('PASS shared route, workflow ownership and permission navigation')
