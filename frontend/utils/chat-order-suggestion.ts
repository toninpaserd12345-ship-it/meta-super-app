// Only use explicit, recent, inbound text. No network request or AI inference;
// catalog matches are suggestions until staff confirms the actual order.
export type DraftMessage={id:string;inbound?:boolean;platform:string;type:string;message:string;timestamp:string}
type CatalogProduct={id:string;name:string;code?:string;colors?:string;sizes?:string;status?:string}
type Branch={id:string;name:string;code?:string;address?:string;district?:string;province?:string}
const normalize=(s:string)=>s.normalize('NFKC').trim().toLowerCase().replace(/\s+/g,' ')
const unique=(xs:string[])=>[...new Set(xs.filter(Boolean))]
const options=(s?:string)=>(s||'').split(',').map(x=>x.trim()).filter(Boolean)
function matches(text:string,value:string){
 const x=normalize(value)
 if(!x)return false
 if(/^[a-z0-9_-]+$/.test(x)){
  return text.split(/[^a-z0-9_-]+/).includes(x)
 }
 return text.includes(x)
}
function labelled(lines:string[],labels:string,loose=false){
 const re=new RegExp('^(?:'+labels+')'+(loose?'(?:\\s*[:：=]\\s*|\\s+)':'\\s*[:：=]\\s*')+'(.+)$','iu')
 return unique(lines.map(line=>line.match(re)?.[1]?.trim()||''))
}
function time(s:string){const n=Number(s);return Number.isFinite(n)&&n>0?n<1e11?n*1000:n:Date.parse(s)}
const branchClean=(x:string)=>normalize(x).replace(/^(?:ສາຂາ|สาขา|branch)\s*/iu,'').replace(/^(?:ບ້ານ|บ้าน|ban)\s*/iu,'').replace(/\s+/g,'')
const branchBare=(x:string)=>branchClean(x).replace(/\([^()]+\)$/u,'')
const districtKey=(x:string)=>normalize(x).replace(/^(?:ເມືອງ|เมือง|อำเภอ|district)\s*/iu,'').replace(/\s+/g,'')
const provinceKey=(x:string)=>normalize(x).replace(/^(?:ແຂວງ|แขวง|จังหวัด|province)\s*/iu,'').replace(/\s+/g,'')
function inRegion(b:Branch,district:string,province:string){return (!district||!!b.district&&districtKey(b.district)===districtKey(district))&&(!province||!!b.province&&provinceKey(b.province)===provinceKey(province))}
function exactBranches<T extends Branch>(branches:T[],hint:string):T[]{
 const value=branchClean(hint)
 if(!value)return []
 const code=branches.filter(b=>!!b.code&&normalize(b.code)===normalize(hint))
 if(code.length)return code
 const qualified=/\([^()]+\)$/u.test(value)
 return branches.filter(b=>qualified?branchClean(b.name)===value:branchBare(b.name)===value||!!b.address&&branchClean(b.address)===value)
}
export function matchDraftBranch<T extends Branch>(branches:T[],hint:string,district="",province=""):T|undefined{
 const found=exactBranches(branches.filter(b=>inRegion(b,district,province)),hint)
 return found.length===1?found[0]:undefined
}
// Damerau-like edit distance catches a misspelling or adjacent transposition.
// Match only actual directory records; staff reviews the prefilled draft.
function spellingDistance(a:string,b:string):number{
 const fold=(value:string)=>value.replace(/ໍາ/g,'ຳ').replace(/ํา/g,'ำ')
 const x=Array.from(fold(a)),y=Array.from(fold(b))
 if(Math.abs(x.length-y.length)>3)return 99
 let prior=Array.from({length:y.length+1},(_,i)=>i),older=prior
 for(let i=1;i<=x.length;i++){
  const row=[i]
  for(let j=1;j<=y.length;j++){
   let n=Math.min(row[j-1]!+1,prior[j]!+1,prior[j-1]!+(x[i-1]===y[j-1]?0:1))
   if(i>1&&j>1&&x[i-1]===y[j-2]&&x[i-2]===y[j-1])n=Math.min(n,older[j-2]!+1)
   row.push(n)
  }
  older=prior;prior=row
 }
 return prior[y.length]!
}
function scoreDraftBranches<T extends Branch>(candidates:T[],hint:string):{b:T;d:number}[]{
 const exact=exactBranches(candidates,hint)
 if(exact.length)return exact.map(b=>({b,d:0}))
 const value=branchClean(hint),length=Array.from(value).length
 if(length<4||length>80||/[0-9]/.test(value))return []
 const qualified=/\([^()]+\)$/u.test(value)
 const cutoff=length<5?1:length<13?2:3
 return candidates.map(b=>({b,d:Math.min(spellingDistance(value,qualified?branchClean(b.name):branchBare(b.name)),b.address&&!qualified?spellingDistance(value,branchClean(b.address)):99)}))
 .filter(x=>x.d<=cutoff&&x.d/length<=0.4)
 .sort((a,b)=>a.d-b.d||a.b.id.localeCompare(b.b.id))
}
export function rankDraftBranches<T extends Branch>(branches:T[],hint:string,district="",province=""):T[]{
 const regional=branches.filter(b=>inRegion(b,district,province))
 return scoreDraftBranches(regional.length?regional:branches,hint).slice(0,3).map(x=>x.b)
}
// Prefill a single best match, never resolve a tie by arbitrary ID or ignore
// explicit geographic constraints. This is a draft, not a carrier booking.
export function chooseDraftBranch<T extends Branch>(branches:T[],hint:string,district="",province=""):T|undefined{
 const scores=scoreDraftBranches(branches.filter(b=>inRegion(b,district,province)),hint)
 const best=scores[0],next=scores[1]
 return best&&(!next||best.d<next.d)?best.b:undefined
}
export function suggestChatOrder(messages:DraftMessage[],products:CatalogProduct[],now=Date.now(),cutoff=0,contextProductId=""){
 const sorted=messages.filter(m=>Number.isFinite(time(m.timestamp))).slice().sort((a,b)=>time(a.timestamp)-time(b.timestamp))
 const priorOrder=sorted.filter(m=>m.platform==='system'&&m.type==='order_created').at(-1)
 const after=Math.max(cutoff,priorOrder?time(priorOrder.timestamp):0,now-2*3600000)
 const recent=sorted.filter(m=>m.inbound===true&&['facebook','instagram','whatsapp'].includes(m.platform)&&m.type==='text'&&time(m.timestamp)>after&&time(m.timestamp)<=now+60000).slice(-12)
 const lines=recent.flatMap(m=>m.message.split(/[\n,;]+|\s+(?=(?:ເມືອງ|ແຂວງ|อำเภอ|จังหวัด|district|province)\s)/iu)).map(x=>x.trim()).filter(x=>x&&x.length<=250)
 const text=normalize(lines.join(' '))
 // Questions, negative/correction wording and multiple conflicting facts are
 // not a confirmed selection. Keep manual entry available.
 if(!lines.length||/[?？]|ບໍ່ເອົາ|ຍົກເລີກ|ປ່ຽນ|ไม่เอา|ยกเลิก|เปลี่ยน|\bcancel\b|\bchange\b/iu.test(text))return null
 const purchaseRequested=lines.some(line=>/^(?:ຂໍສັ່ງ|ສັ່ງ|ເອົາ|ขอสั่ง|สั่ง|เอา|ซื้อ|i want\b|order\b|take\b)/iu.test(line)&&!/ແນວໃດ|ເທົ່າໃດ|ທໍ່ໃດ|ລາຄາ|วิธี|อย่างไร|เท่าไหร่|ราคา|how\b/iu.test(line))
 const requested=labelled(lines,'ສິນຄ້າ|สินค้า|product|sku')
 const found=products.filter(p=>requested.length?requested.some(x=>normalize(x)===normalize(p.name)||normalize(x)===normalize(p.code||'')):matches(text,p.name)||!!p.code&&matches(text,p.code))
 const name=labelled(lines,'ຊື່(?:ຜູ້ຮັບ)?|ชื่อ(?:ผู้รับ)?|receiver|recipient|name',true)
 const phoneCandidates=unique(lines.flatMap(line=>{
  const value=line.match(/^(?:ເບີ(?:ໂທ)?|ໂທ|เบอร์(?:โทร)?|โทร|phone|tel)\s*[:：=]?\s*(.+)$/iu)?.[1]||line
  const compact=value.replace(/[\s()-]/g,'')
  return /^(?:\+856|00856|856|0)?(?:20\d{8}|30\d{7})$/.test(compact)||/^\d{8}$/.test(compact)&&(value!==line||name.length===1||purchaseRequested)||/^\+?\d{7,15}$/.test(compact)&&(value!==line||purchaseRequested)?[compact]:[]
 }))
 const phones=phoneCandidates.filter(value=>/^(?:\+856|00856|856|0)?(?:20\d{8}|30\d{7})$/.test(value)||/^\d{8}$/.test(value))
 const phoneUncertain=phoneCandidates.length>1||phoneCandidates.length>phones.length

 const branch=unique([...labelled(lines,'ສາຂາ(?:ປາຍທາງ)?|สาขา(?:ปลายทาง)?|branch',true),...lines.filter(x=>/^FCS-[A-Z]+-\d+$/i.test(x))])
 const address=labelled(lines,'ທີ່ຢູ່|ที่อยู่|address',true)
 const districts=labelled(lines,"ເມືອງ|เมือง|อำเภอ|district",true)
 const provinces=labelled(lines,"ແຂວງ|แขวง|จังหวัด|province",true)
 const villages=unique(lines.filter(x=>/^(?:ບ້ານ|บ้าน)\s*[^\d:：=]+$/u.test(x)))
 if(!branch.length&&villages.length===1)branch.push(villages[0]!)
 else if(!branch.length&&villages.length>1)branch.push(...villages)
 const qty=unique([...labelled(lines,'ຈຳນວນ|จำนวน|qty|quantity'),...Array.from(text.matchAll(/(?:^|\s)(\d{1,3})\s*(?:ໂຕ|ຕົວ|ອັນ|ຊິ້ນ|ตัว|ชิ้น|pcs?)(?:\s|$)/giu),m=>m[1]!)])
 const product=found.length===1&&requested.length<=1?found[0]:!found.length&&!requested.length?products.find(p=>p.id===contextProductId):undefined
 const pick=(values:string[],explicit:string[])=>{const hits=values.filter(v=>explicit.length?explicit.some(x=>normalize(x)===normalize(v)):matches(text,v));return hits.length===1&&explicit.length<=1?hits[0]!:''}
 const colors=labelled(lines,'ສີ|สี|color')
 const sizes=labelled(lines,'ໄຊສ໌|ໄຊ|ເບີ|ຂະໜາດ|ไซซ์|ไซส์|ขนาด|size')
 const color=product?pick(options(product.colors),colors):''
 const size=product?pick(options(product.sizes),sizes):''
 const quantity=qty.length===1&&/^\d{1,3}$/.test(qty[0]!)&&Number(qty[0])>0?Number(qty[0]):0
 const hasEvidence=!!(product&&(found.length||color||size||quantity))||found.length>1||branch.length>0||address.length>0||phones.length===1||phoneUncertain||purchaseRequested
 if(!hasEvidence)return null
 return {productId:product?.id||'',productName:product?.name||'',color,size,quantity,name:name.length===1?name[0]!:'',phone:phones.length===1&&!phoneUncertain?phones[0]!:'',branch:branch.length===1?branch[0]!:'',district:districts.length===1?districts[0]!:'',province:provinces.length===1?provinces[0]!:'',regionUncertain:districts.length>1||provinces.length>1,address:address.length===1?address[0]!:'',branchUncertain:branch.length>1,phoneUncertain,nameUncertain:name.length>1,productUncertain:found.length>1||requested.length>1,sourceId:recent.at(-1)?.id||'',sourceTime:recent.length?time(recent.at(-1)!.timestamp):0}
}
