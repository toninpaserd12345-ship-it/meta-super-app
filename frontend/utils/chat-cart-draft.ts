// Draft extraction only: never reserves inventory, submits a bill or sends a reply.
export type DraftProduct={id:string;name:string;code?:string;colors?:string;sizes?:string}
export type DraftLine={productId:string;productName:string;color:string;size:string;quantity:number;needsReview:boolean}
type CartDraftMessage={id:string;platform:string;type:string;inbound?:boolean;message:string;timestamp:string}
export type CartDraft={items:DraftLine[];reason:'review'|'ambiguous'|'none';sourceIds:string[]}

const normal=(s:string)=>s.normalize('NFKC').trim().toLowerCase().replace(/\s+/g,' ')
const opts=(s?:string)=>(s||'').split(',').map(x=>x.trim()).filter(Boolean)
const tokens=(s:string)=>normal(s).split(/[^a-z0-9_-]+/)
const unique=(a:string[])=>[...new Set(a.filter(Boolean))]
const time=(s:string)=>{const n=Number(s);return Number.isFinite(n)&&n>0?n<1e11?n*1000:n:Date.parse(s)}
const unsafe=/[?？]|ບໍ່ເອົາ|ຍົກເລີກ|ປ່ຽນ|ຖາມລາຄາ|ไม่เอา|ยกเลิก|เปลี่ยน|ถามราคา|ราคาเท่าไหร่|มีไหม|\b(?:cancel|change|how much|available)\b/iu
const contactCorrection=/^(?:ຂໍປ່ຽນ|ປ່ຽນ|ຂໍແກ້|ແກ້|ขอเปลี่ยน|เปลี่ยน|ขอแก้|แก้ไข|change|correct)\s*(?=(?:ເບີໂທ|ເບີຕິດຕໍ່|ທີ່ຢູ່|ສາຂາ|ບ້ານ|ຊື່|เบอร์โทร|ที่อยู่|สาขา|บ้าน|ชื่อ|phone\b|address\b|branch\b|name\b))/iu
const identity=/^(?:ຊື່|ເບີ(?:ໂທ)?|ໂທ|ທີ່ຢູ່|ບ້ານ|ເມືອງ|ແຂວງ|ສາຂາ|ชื่อ|เบอร์|โทร|ที่อยู่|บ้าน|อำเภอ|จังหวัด|สาขา|name|phone|address|receiver|recipient|branch|district|province)\s*[:：=]?/iu
const field=/^(?:ສີ|ໄຊສ໌|ໄຊ|ເບີ|ຂະໜາດ|ຈຳນວນ|สี|ไซซ์|ไซส์|ขนาด|จำนวน|color|size|qty|quantity)\s*[:：=]/iu
const label=/^(?:ສິນຄ້າ|สินค้า|product|sku)\s*[:：=]\s*/iu
function startsWithProduct(row:string,p:DraftProduct){
 const text=normal(row.replace(label,''))
 return [p.code,p.name].filter(Boolean).some(x=>{
  const key=normal(x!)
  if(!key)return false
  if(/^[a-z0-9_-]+$/.test(key))return tokens(text)[0]===key
  return text===key||text.startsWith(key+' ')||text.startsWith(key+':')
 })
}
function pick(text:string,values:string[],labels:string){
 const expression=new RegExp('(?:^|\\s)(?:'+labels+')\\s*[:：=]\\s*([^\\n]+)','iu')
 const explicit=text.match(expression)?.[1]?.trim()
 const matched=values.filter(v=>{
  const key=normal(v)
  if(explicit)return normal(explicit)===key
  return /^[a-z0-9_-]+$/.test(key)?tokens(text).includes(key):normal(text).includes(key)
 })
 return matched.length===1?matched[0]!:''
}
function makeLine(p:DraftProduct,rows:string[]):DraftLine{
 const body=rows.join('\n')
 // Parse only within this product's line; never borrow another row's variant.
 const color=pick(body,opts(p.colors),'ສີ|สี|color')
 const size=pick(body,opts(p.sizes),'ໄຊສ໌|ໄຊ|ຂະໜາດ|ไซซ์|ไซส์|ขนาด|size')
 const quantities=unique([
  ...Array.from(body.matchAll(/(?:^|\n)(?:ຈຳນວນ|จำนวน|qty|quantity)\s*[:：=]\s*(\d{1,3})(?:\s|$)/giu),m=>m[1]!),
  ...Array.from(body.matchAll(/(?:^|\s)(\d{1,3})\s*(?:ໂຕ|ຕົວ|ອັນ|ຊິ້ນ|ตัว|ชิ้น|pcs?)(?:\s|$)/giu),m=>m[1]!)
 ])
 const quantity=quantities.length===1?Number(quantities[0]):0
 return {productId:p.id,productName:p.name,color,size,quantity,needsReview:!quantity||!!opts(p.colors).length&&!color||!!opts(p.sizes).length&&!size}
}
export function extractChatCart(messages:CartDraftMessage[],products:DraftProduct[],now=Date.now(),cutoff=0):CartDraft{
 const sorted=messages.filter(m=>Number.isFinite(time(m.timestamp))).slice().sort((a,b)=>time(a.timestamp)-time(b.timestamp))
 const order=sorted.filter(m=>m.platform==='system'&&m.type==='order_created').at(-1)
 const since=Math.max(cutoff,order?time(order.timestamp):0,now-2*3600000)
 const recent=sorted.filter(m=>m.inbound===true&&['facebook','instagram','whatsapp'].includes(m.platform)&&m.type==='text'&&time(m.timestamp)>since&&time(m.timestamp)<=now+60000).slice(-12)
 const sourceIds=recent.map(m=>m.id)
 const rows=recent.flatMap(m=>m.message.split(/[\n,;]+/u)).map(x=>x.trim().replace(contactCorrection,'')).filter(x=>x&&x.length<=250)
 if(!rows.length)return {items:[],reason:'none',sourceIds}
 if(rows.some(row=>unsafe.test(row)))return {items:[],reason:'ambiguous',sourceIds}
 const groups:{product:DraftProduct;rows:string[]}[]=[]
 let current:typeof groups[number]|undefined
 for(const row of rows){
  if(field.test(row)&&current){current.rows.push(row);continue}
  if(identity.test(row)){current=undefined;continue}
  const hits=products.filter(p=>startsWithProduct(row,p))
  const mentionedCodes=products.filter(p=>p.code&&tokens(row).includes(normal(p.code)))
  if(mentionedCodes.length>1)return {items:[],reason:'ambiguous',sourceIds}
  if(hits.length>1)return {items:[],reason:'ambiguous',sourceIds}
  if(hits.length===1){
   current={product:hits[0]!,rows:[row]};groups.push(current)
  }else if(label.test(row)){return {items:[],reason:'ambiguous',sourceIds}}
  else current=undefined
 }
 // Never silently drop unparsed products or combine repeated identical items.
 // Only the explicit multi-item case is eligible; single-item parsing stays in
 // the existing chat draft assistant.
 if(groups.length<2||groups.length>20)return {items:[],reason:groups.length>20?'ambiguous':'none',sourceIds}
 const items=groups.map(g=>makeLine(g.product,g.rows))
 const keys=items.map(i=>JSON.stringify([i.productId,i.color,i.size]))
 const duplicates=keys.some((key,index)=>keys.indexOf(key)!==index)
 return {items,reason:duplicates||items.some(i=>i.needsReview)?'ambiguous':'review',sourceIds}
}
