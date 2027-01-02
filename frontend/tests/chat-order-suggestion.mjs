import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const src=ts.transpile(readFileSync(new URL('../utils/chat-order-suggestion.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022})
const exports={};new Function('exports',src)(exports)
const {suggestChatOrder,matchDraftBranch}=exports
const now=Date.parse('2027-01-02T11:00:00Z')
const m=(message,extra={})=>({id:'msg',platform:'facebook',type:'text',inbound:true,timestamp:String(now-1000),message,...extra})
const products=[{id:'shirt',name:'ເສື້ອ',code:'SH001',colors:'ດຳ,ຂາວ',sizes:'S,M,L'},{id:'pants',name:'ໂສ້ງ',code:'P002',colors:'ດຳ',sizes:'M,L'}]
const input=m('ເສື້ອ ສີດຳ M 2 ໂຕ\nຊື່: Tonxay\nເບີໂທ: 020 99294588\nສາຂາ ບ້ານໂຊກຄຳ')
const d=suggestChatOrder([input],products,now)
assert.equal(d.productId,'shirt');assert.equal(d.color,'ດຳ');assert.equal(d.size,'M');assert.equal(d.quantity,2);assert.equal(d.name,'Tonxay');assert.equal(d.phone,'02099294588');assert.equal(d.branch,'ບ້ານໂຊກຄຳ')
assert.equal(suggestChatOrder([m('SH001 M L')],products,now).size,'')
assert.equal(suggestChatOrder([m('SH001')],products,now).quantity,0)
assert.equal(suggestChatOrder([m('SH001 P002')],products,now).productId,'')
assert.equal(suggestChatOrder([m('ສີດຳ M 2 ໂຕ')],products,now,0,'shirt').productId,'shirt')
assert.equal(suggestChatOrder([m('Hello')],products,now,0,'shirt'),null)
assert.equal(suggestChatOrder([m('SH001?')],products,now),null)
assert.equal(suggestChatOrder([m('SH001',{inbound:false})],products,now),null)
assert.equal(suggestChatOrder([m('SH001',{timestamp:String(now-3*3600000)})],products,now),null)
assert.equal(suggestChatOrder([input,m('order',{platform:'system',type:'order_created',timestamp:String(now)})],products,now),null)
assert.equal(suggestChatOrder([input],products,now,now),null)
const branches=[{id:'1',name:'ສາຂາ ບ້ານໂຊກຄຳ',code:'FCS-PM-0233'},{id:'2',name:'ບ້ານອື່ນ',code:'FCS-PM-0001'}]
assert.equal(matchDraftBranch(branches,d.branch).id,'1')
assert.equal(matchDraftBranch(branches,'FCS-PM-0233').id,'1')
assert.equal(matchDraftBranch([...branches,{id:'3',name:'ບ້ານໂຊກຄຳ'}],d.branch),undefined)
assert.equal(matchDraftBranch(branches,'ໂຊກ'),undefined)
console.log('PASS chat suggestions only use recent inbound evidence, unique product and branch, no default quantity/ambiguous variant, no replay after order')
const cache={};new Function('exports',ts.transpile(readFileSync(new URL('../utils/directory-request.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(cache)
let calls=0
const fetcher=async()=>++calls
const requests=[cache.coalesceDirectoryRequest('A',fetcher),cache.coalesceDirectoryRequest('A',fetcher),cache.coalesceDirectoryRequest('B',fetcher)]
assert.deepEqual(await Promise.all(requests),[1,1,2])
assert.equal(await cache.coalesceDirectoryRequest('A',fetcher),3)
await assert.rejects(cache.coalesceDirectoryRequest('A',()=>Promise.reject(Error('synthetic failure'))))
assert.equal(await cache.coalesceDirectoryRequest('A',fetcher),4)
console.log('PASS concurrent origin/destination lookups share one workspace request; different tenants and failed retries remain isolated')

const realShape=[{id:'233',name:'ສາຂາ ໂຊກຄຳ(ເມືອງ ໄຊເສດຖາ)',code:'FCS-PM-0233',address:'ບ້ານ ໂຊກຄຳ'}]
assert.equal(matchDraftBranch(realShape,'ບ້ານໂຊກຄຳ').id,'233')
assert.equal(matchDraftBranch(realShape,'ໂຊກຄຳ').id,'233')
assert.equal(matchDraftBranch([...realShape,{id:'other',name:'ສາຂາ ໂຊກຄຳ(ເມືອງອື່ນ)'}],'ໂຊກຄຳ'),undefined)
assert.equal(matchDraftBranch([...realShape,{id:'other',name:'ສາຂາ ໂຊກຄຳ(ເມືອງອື່ນ)'}],'ໂຊກຄຳ(ເມືອງ ໄຊເສດຖາ)').id,'233')
console.log('PASS actual Anousith branch label and village alias; same-name branches remain ambiguous')
const rank=exports.rankDraftBranches
assert.equal(matchDraftBranch(realShape,'ບ້ານໂຊກຄັມ'),undefined)
assert.equal(rank(realShape,'ບ້ານໂຊກຄັມ')[0]?.id,'233')
assert.equal(rank(realShape,'ທົ່ງນາສະຫວ່າງ').length,0)
assert.equal(rank(realShape,'12345').length,0)
assert.equal(rank([...realShape,{id:'other',name:'ສາຂາ ໂຊກຄຳ(ເມືອງອື່ນ)'}],'ໂຊກຄຳ').length,2)
assert.equal(suggestChatOrder([m('SH001 M 2 ໂຕ\nບ້ານໂຊກຄຳ')],products,now).branch,'ບ້ານໂຊກຄຳ')
console.log('PASS typo shortlist and unlabelled village extraction')
const regional=[{...realShape[0],district:'ເມືອງ ໄຊເສດຖາ',province:'ນະຄອນຫຼວງ'},{id:'other',name:'ສາຂາ ໂຊກຄຳ(ເມືອງອື່ນ)',district:'ເມືອງອື່ນ',province:'ອື່ນ'}]
assert.equal(matchDraftBranch(regional,'ບ້ານໂຊກຄຳ','ໄຊເສດຖາ','ນະຄອນຫຼວງ')?.id,'233')
assert.equal(matchDraftBranch(regional,'ບ້ານໂຊກຄຳ','ຜິດເມືອງ'),undefined)
assert.equal(rank(regional,'ບ້ານໂຊກຄັມ','ໄຊເສດຖາ').length,1)
const area=suggestChatOrder([m('SH001 M 2 ໂຕ\nບ້ານໂຊກຄຳ ເມືອງ ໄຊເສດຖາ ແຂວງ ນະຄອນຫຼວງ')],products,now)
assert.equal(area.branch,'ບ້ານໂຊກຄຳ');assert.equal(area.district,'ໄຊເສດຖາ');assert.equal(area.province,'ນະຄອນຫຼວງ')
console.log('PASS district and province evidence disambiguate branches, unknown region prevents auto-selection')

const addressOnly=suggestChatOrder([m('ບ້ານໂຊກຄຳ')],products,now)
assert.equal(addressOnly.branch,'ບ້ານໂຊກຄຳ');assert.equal(addressOnly.productId,'');assert.equal(addressOnly.quantity,0)
console.log('PASS address-only chat preserves draft assistance without inventing an item or quantity')

const choose=exports.chooseDraftBranch
assert.equal(choose(regional,'ບ້ານໂຊກຄັມ','ໄຊເສດຖາ')?.id,'233')
assert.equal(choose(regional,'ບ້ານໂຊກຄັມ'),undefined)
assert.equal(choose(regional,'ບ້ານໂຊກຄັມ','ຜິດເມືອງ'),undefined)
assert.equal(choose(regional,'ບ້ານໂຊກຄຳ','ໄຊເສດຖາ')?.id,'233')
assert.equal(choose(regional,'FCS-PM-0233')?.id,'233')
assert.equal(choose(regional,'12345'),undefined)
assert.equal(choose([{id:'a',name:'ບ້ານໂຊກຄຳ'},{id:'b',name:'ບ້ານໂຊກຄາ'}],'ບ້ານໂຊກຄຳ')?.id,'a')
console.log('PASS best verified branch prefilled for staff review; ties, contradictory region and unknown code never guessed')

const scattered=[m('ສະບາຍດີ',{timestamp:String(now-3000)}),m('ສັ່ງສິນຄ້າແນ່',{timestamp:String(now-2000)}),m('123456789')]
const incomplete=suggestChatOrder(scattered,products,now)
assert.ok(incomplete)
assert.equal(incomplete.productId,'')
assert.equal(incomplete.quantity,0)
assert.equal(incomplete.phone,'')
assert.equal(incomplete.phoneUncertain,true)
assert.equal(suggestChatOrder([m('ສັ່ງສິນຄ້າແນ່'),m('12345678')],products,now).phone,'12345678')
assert.equal(suggestChatOrder([m('ສັ່ງສິນຄ້າແນວໃດ')],products,now),null)
assert.equal(suggestChatOrder([m('ສັ່ງສິນຄ້າແນ່'),m('ຍົກເລີກ')],products,now),null)
console.log('PASS greeting plus purchase intent and incomplete phone show reviewable draft without guessing recipient or items')
