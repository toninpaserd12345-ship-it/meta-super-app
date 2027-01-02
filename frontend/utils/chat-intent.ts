// Interpret only recent, unanswered inbound messages. This proposes actions;
// it never sends, creates orders, confirms payments, or changes carrier status.
type IntentMessage={id:string;platform:string;type:string;inbound?:boolean;message:string;timestamp:string}
type IntentProduct={id:string;name:string;code?:string;status?:string;currency?:string;colors?:string;sizes?:string;variants?:string;salePrice?:number|null}
export type ChatIntentKind='price'|'stock'|'purchase'|'change'|'cancel'|'tracking'|'shipping_fee'|'payment'|'complaint'|'attachment'
export type ChatIntent={kind:ChatIntentKind;sourceId:string;productId?:string;productName?:string;price?:number;currency?:string}
const normalize=(v:string)=>v.normalize('NFKC').trim().toLowerCase().replace(/\s+/g,' ')
const date=(s:string)=>{const n=Number(s);return Number.isFinite(n)&&n>0?n<1e11?n*1000:n:Date.parse(s)}
const inbound=(m:IntentMessage)=>m.inbound===true&&['facebook','instagram','whatsapp'].includes(m.platform)
const isMatch=(text:string,value?:string)=>{
 const x=normalize(value||'')
 if(!x)return false
 if(/^[a-z0-9_-]+$/.test(x))return text.split(/[^a-z0-9_-]+/).includes(x)
 return text.includes(x)
}
const payment=/ສະລິບ|ສະລິບໂອນ|ໂອນແລ້ວ|ເງິນໂອນ|สลิป|โอนแล้ว|หลักฐานการโอน|\b(?:paid|payment|receipt|transfer)\b/iu
const cancel=/ຍົກເລີກ|ບໍ່ເອົາ|ບໍ່ຊື້|ยกเลิก|ไม่เอา|ไม่ซื้อ|\bcancel\b/iu
const change=/ປ່ຽນ|ແກ້ທີ່ຢູ່|เปลี่ยน|แก้ที่อยู่|\b(?:change|edit address)\b/iu
const complaint=/ເສຍຫາຍ|ຮ້ອງຮຽນ|ຂອງຜິດ|ຂອງບໍ່ຄົບ|เสียหาย|ร้องเรียน|ของผิด|ของไม่ครบ|\b(?:damaged|complaint|missing item|wrong item)\b/iu
const tracking=/ຂອງຢູ່ໃສ|ເຄື່ອງຮອດ|ເລກພັດສະດຸ|ຕິດຕາມເຄື່ອງ|ของอยู่ไหน|ถึงไหน|เลขพัสดุ|ติดตามพัสดุ|\b(?:tracking|where is my order|delivery status)\b/iu
const shipping=/ຄ່າສົ່ງ|ຄ່າຂົນສົ່ງ|ค่าส่ง|ค่าขนส่ง|\b(?:shipping fee|delivery fee)\b/iu
const price=/ລາຄາ|ທໍ່ໃດ|ເທົ່າໃດ|ราคา|เท่าไหร่|\b(?:price|how much)\b/iu
const stock=/ມີບໍ|ຍັງມີ|ມີແດ່|ມີໄຊ|ມີສີ|ຂອງໝົດ|มีไหม|ยังมี|มีสี|มีไซ|ของหมด|\b(?:stock|available|in stock)\b/iu
const purchase=/^(?:ເອົາ|ສັ່ງ|ຂໍສັ່ງ|เอา|สั่ง|ขอสั่ง|ซื้อ|\bi want\b|\border\b|\btake\b)/iu
function explicitPrice(p:IntentProduct,text:string){
 if(p.status!=='active'||!['LAK','THB','USD'].includes(p.currency||''))return undefined
 const base=p.salePrice
 if(!p.variants)return typeof base==='number'&&Number.isFinite(base)&&base>0?base:undefined
 try{
  const parsed=JSON.parse(p.variants)
  if(!Array.isArray(parsed))return undefined
  if(!parsed.length)return typeof base==='number'&&Number.isFinite(base)&&base>0?base:undefined
  const enabled=parsed.filter(v=>v&&typeof v==='object'&&!v.disabled)
  if(!enabled.length)return undefined
  const colors=(p.colors||'').split(',').filter(v=>isMatch(text,v))
  const sizes=(p.sizes||'').split(',').filter(v=>isMatch(text,v))
  if(colors.length>1||sizes.length>1)return undefined
  const hits=enabled.filter(v=>(!colors.length||v.color===colors[0])&&(!sizes.length||v.size===sizes[0]))
  if(!hits.length)return undefined
  const prices=hits.map(v=>v.price??base)
  return prices.every(x=>typeof x==='number'&&Number.isFinite(x)&&x>0)&&new Set(prices).size===1?prices[0]:undefined
 }catch{return undefined}
}
export function classifyChatIntent(messages:IntentMessage[],products:IntentProduct[],contextProductId='',now=Date.now()):ChatIntent|null{
 const recent=messages.filter(m=>date(m.timestamp)>now-30*60_000&&date(m.timestamp)<=now+60_000).slice().sort((a,b)=>date(a.timestamp)-date(b.timestamp))
 const latest=recent.at(-1)
 if(!latest||!inbound(latest))return null
 const after=recent.findLastIndex(m=>!inbound(m))
 const unanswered=recent.slice(after+1).filter(inbound).slice(-4)
 let text=normalize(unanswered.filter(m=>m.type==='text').map(m=>m.message).join(' '))
 const last=normalize(latest.type==='text'?latest.message:'')
 let kind:ChatIntentKind|undefined
 if(latest.type!=='text'){
  // Never classify an arbitrary photo as proof of payment.
  let caption=''
  if(latest.type==='wa_attachment')try{const a=JSON.parse(latest.message);caption=typeof a.caption==='string'?a.caption:''}catch{}
  kind=payment.test(text+' '+caption)?'payment':'attachment'
 }else{
  const classify=(s:string):ChatIntentKind|undefined=>cancel.test(s)?'cancel':change.test(s)?'change':complaint.test(s)?'complaint':tracking.test(s)?'tracking':shipping.test(s)?'shipping_fee':payment.test(s)?'payment':price.test(s)?'price':stock.test(s)?'stock':purchase.test(s)&&!/[?？]/u.test(s)?'purchase':undefined
  kind=classify(last)||unanswered.slice().reverse().filter(m=>m.type==='text').map(m=>classify(normalize(m.message))).find(Boolean)||classify(text)
 }
 if(!kind)return null
 const result:ChatIntent={kind,sourceId:latest.id}
 if(!['price','stock','purchase'].includes(kind))return result
 // A new explicitly mentioned product wins over an older referral. Multiple
 // product matches are not collapsed into one quote.
 const named=products.filter(p=>isMatch(last,p.code)||isMatch(last,p.name))
 const combined=products.filter(p=>isMatch(text,p.code)||isMatch(text,p.name))
 const choices=named.length?named:combined
 const found=choices.length===1?choices[0]:!choices.length?products.find(p=>p.id===contextProductId):undefined
 if(!found)return result
 result.productId=found.id;result.productName=found.name
 if(kind==='price'){
  const value=explicitPrice(found,text)
  if(value!==undefined){result.price=value;result.currency=found.currency}
 }
 return result
}
