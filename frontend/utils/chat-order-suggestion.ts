// Only use explicit, recent, inbound text. No network request or AI inference;
// catalog matches are suggestions until staff confirms the actual order.
export type DraftMessage={id:string;inbound?:boolean;platform:string;type:string;message:string;timestamp:string}
type CatalogProduct={id:string;name:string;code?:string;colors?:string;sizes?:string;status?:string}
type Branch={id:string;name:string;code?:string;address?:string}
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
export function matchDraftBranch(branches:Branch[],hint:string):Branch|undefined{
 const clean=(x:string)=>normalize(x).replace(/^(?:ສາຂາ|สาขา|branch)\s*/iu,'').replace(/^(?:ບ້ານ|บ้าน|ban)\s*/iu,'').replace(/\s+/g,'')
 const value=clean(hint)
 if(!value)return
 const code=branches.filter(b=>!!b.code&&normalize(b.code)===normalize(hint))
 if(code.length)return code.length===1?code[0]:undefined
 // Carrier labels commonly include the district in parentheses, while chat
 // contains only the village. Match a whole alias, never a fuzzy substring.
 const bare=(x:string)=>clean(x).replace(/\([^()]+\)$/u,'')
 const qualified=/\([^()]+\)$/u.test(value)
 const found=branches.filter(b=>qualified?clean(b.name)===value:bare(b.name)===value||!!b.address&&clean(b.address)===value)
 if(found.length===1)return found[0]
}
export function suggestChatOrder(messages:DraftMessage[],products:CatalogProduct[],now=Date.now(),cutoff=0,contextProductId=""){
 const sorted=messages.filter(m=>Number.isFinite(time(m.timestamp))).slice().sort((a,b)=>time(a.timestamp)-time(b.timestamp))
 const priorOrder=sorted.filter(m=>m.platform==='system'&&m.type==='order_created').at(-1)
 const after=Math.max(cutoff,priorOrder?time(priorOrder.timestamp):0,now-2*3600000)
 const recent=sorted.filter(m=>m.inbound===true&&['facebook','instagram','whatsapp'].includes(m.platform)&&m.type==='text'&&time(m.timestamp)>after&&time(m.timestamp)<=now+60000).slice(-12)
 const lines=recent.flatMap(m=>m.message.split(/[\n,;]+/)).map(x=>x.trim()).filter(x=>x&&x.length<=250)
 const text=normalize(lines.join(' '))
 // Questions, negative/correction wording and multiple conflicting facts are
 // not a confirmed selection. Keep manual entry available.
 if(!lines.length||/[?？]|ບໍ່ເອົາ|ຍົກເລີກ|ປ່ຽນ|ไม่เอา|ยกเลิก|เปลี่ยน|\bcancel\b|\bchange\b/iu.test(text))return null
 const requested=labelled(lines,'ສິນຄ້າ|สินค้า|product|sku')
 const found=products.filter(p=>requested.length?requested.some(x=>normalize(x)===normalize(p.name)||normalize(x)===normalize(p.code||'')):matches(text,p.name)||!!p.code&&matches(text,p.code))
 const name=labelled(lines,'ຊື່(?:ຜູ້ຮັບ)?|ชื่อ(?:ผู้รับ)?|receiver|recipient|name',true)
 const phones=unique(lines.flatMap(line=>{
  const value=line.match(/^(?:ເບີ(?:ໂທ)?|ໂທ|เบอร์(?:โทร)?|โทร|phone|tel)\s*[:：=]?\s*(.+)$/iu)?.[1]||line
  const compact=value.replace(/[\s()-]/g,'')
  return /^(?:\+856|00856|856|0)?(?:20\d{8}|30\d{7})$/.test(compact)||/^\d{8}$/.test(compact)&&(value!==line||name.length===1)?[compact]:[]
 }))
 const branch=unique([...labelled(lines,'ສາຂາ(?:ປາຍທາງ)?|สาขา(?:ปลายทาง)?|branch',true),...lines.filter(x=>/^FCS-[A-Z]+-\d+$/i.test(x))])
 const address=labelled(lines,'ທີ່ຢູ່|ที่อยู่|address',true)
 const qty=unique([...labelled(lines,'ຈຳນວນ|จำนวน|qty|quantity'),...Array.from(text.matchAll(/(?:^|\s)(\d{1,3})\s*(?:ໂຕ|ຕົວ|ອັນ|ຊິ້ນ|ตัว|ชิ้น|pcs?)(?:\s|$)/giu),m=>m[1]!)])
 const product=found.length===1&&requested.length<=1?found[0]:!found.length&&!requested.length?products.find(p=>p.id===contextProductId):undefined
 const pick=(values:string[],explicit:string[])=>{const hits=values.filter(v=>explicit.length?explicit.some(x=>normalize(x)===normalize(v)):matches(text,v));return hits.length===1&&explicit.length<=1?hits[0]!:''}
 const colors=labelled(lines,'ສີ|สี|color')
 const sizes=labelled(lines,'ໄຊສ໌|ໄຊ|ເບີ|ຂະໜາດ|ไซซ์|ไซส์|ขนาด|size')
 const color=product?pick(options(product.colors),colors):''
 const size=product?pick(options(product.sizes),sizes):''
 const quantity=qty.length===1&&/^\d{1,3}$/.test(qty[0]!)&&Number(qty[0])>0?Number(qty[0]):0
 const hasEvidence=!!(product&&(found.length||color||size||quantity))||found.length>1||!!(phones.length===1&&(name.length===1||branch.length===1))
 if(!hasEvidence)return null
 return {productId:product?.id||'',productName:product?.name||'',color,size,quantity,name:name.length===1?name[0]!:'',phone:phones.length===1?phones[0]!:'',branch:branch.length===1?branch[0]!:'',address:address.length===1?address[0]!:'',branchUncertain:branch.length>1,phoneUncertain:phones.length>1,nameUncertain:name.length>1,productUncertain:found.length>1||requested.length>1,sourceId:recent.at(-1)?.id||'',sourceTime:recent.length?time(recent.at(-1)!.timestamp):0}
}
