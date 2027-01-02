// Only use explicit, recent, inbound text. No network request or AI inference;
// catalog matches are suggestions until staff confirms the actual order.
export type DraftMessage={id:string;inbound?:boolean;platform:string;type:string;message:string;timestamp:string}
type CatalogProduct={id:string;name:string;code?:string;colors?:string;sizes?:string;status?:string}
type Branch={id:string;name:string;code?:string;address?:string;district?:string;province?:string;provinceId?:string}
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
const contactDigits=(value:string)=>value.replace(/[໐-໙๐-๙０-９]/gu,c=>String(c.charCodeAt(0)-(c.charCodeAt(0)>=0xff10?0xff10:c.charCodeAt(0)>=0x0ed0?0x0ed0:0x0e50))).replace(/[\u200b\u200c\u200d\ufeff]/gu,'')
const addressMarkers=/ຊື່ຜູ້ຮັບ|ຊື່|ເບີໂທ|ເບີຕິດຕໍ່|ເບີ(?=\s*[:：=]?\s*\+?(?:\d[\s().-]*){7})|ທີ່ຢູ່|ສາຂາປາຍທາງ|ສາຂາ|ບ້ານ|ເມືອງ|ແຂວງ|ชื่อผู้รับ|ชื่อ|เบอร์โทร|เบอร์(?=\s*[:：=]?\s*\+?(?:\d[\s().-]*){7})|ที่อยู่|สาขาปลายทาง|สาขา|บ้าน|อำเภอ|จังหวัด|แขวง|เมือง|\b(?:receiver|recipient|name|phone|tel|address|branch|district|province)\b/giu
// Split joined address labels, but keep the official parenthesized branch
// name intact. Never treat a substring of a tracking ID as a phone.
function contactLines(message:string):string[]{
 const value=contactDigits(message)
 return value.split(/[\n,;|]+/u).flatMap(chunk=>{
  const result:string[]=[];let start=0;let depth=0;let previous=0
  for(const match of chunk.matchAll(addressMarkers)){
   const at=match.index||0
   for(const c of chunk.slice(previous,at)){if(c==='(')depth++;else if(c===')')depth=Math.max(0,depth-1)}
   previous=at
   if(depth||at===0)continue
   const before=chunk.slice(start,at).trim()
   // "Address: Ban..." / "Branch: Ban..." are one field, not two.
   if(/^(?:ທີ່ຢູ່|ที่อยู่|address|ສາຂາ(?:ປາຍທາງ)?|สาขา(?:ปลายทาง)?|branch)\s*[:：=]?$/iu.test(before))continue
   result.push(before);start=at
  }
  result.push(chunk.slice(start).trim())
  return result.flatMap(line=>{
   if(/(?:tracking|account number|transaction|ເລກພັດສະດຸ|ເລກບັນຊີ|เลขพัสดุ|เลขบัญชี)/iu.test(line))return [line]
   const matched=line.match(/(?<!\d)((?:(?:\+856|00856|856)\s*0?|0)(?:20(?:[\s().-]*\d){8}|30(?:[\s().-]*\d){7}))(?![\s().-]*\d)/u)
   if(!matched||matched.index===undefined||matched.index===0)return [line]
   const before=line.slice(0,matched.index).trim(),after=line.slice(matched.index+matched[0].length).trim()
   // Keep existing labelled phone fields intact, including invalid suffix.
   if(/^(?:ເບີໂທ|ເບີຕິດຕໍ່|ເບີ|เบอร์โทร|เบอร์|phone|tel)\s*[:：=]?$/iu.test(before))return [line]
   if(after)return [line]
   return [before,matched[1]!].filter(Boolean)
  })
 }).filter(x=>x&&x.length<=250)
}
function contactLabel(lines:string[],labels:string){
 // Lao and Thai users often omit the separator after a field label.
 const re=new RegExp('^(?:'+labels+')\\s*[:：=]?\\s*(.+)$','iu')
 return unique(lines.map(line=>line.match(re)?.[1]?.trim()||''))
}
function domesticPhone(value:string,localAllowed:boolean):{display:string;subscriber:string}|undefined{
 let number=value.replace(/[\s().-]/gu,'')
 if(!/[1-9]/.test(number))return
 const international=/^(?:\+856|00856)/.test(number)||number.startsWith('856')&&number.length>=12
 if(number.startsWith('+856'))number=number.slice(4)
 else if(number.startsWith('00856'))number=number.slice(5)
 else if(number.startsWith('856')&&number.length>=12)number=number.slice(3)
 if(/^0?20\d{8}$/.test(number)&&/[1-9]/.test(number.slice(-8)))return {display:'0'+number.replace(/^0/,''),subscriber:number.slice(-8)}
 if(/^0?30\d{7}$/.test(number)&&/[1-9]/.test(number.slice(-7)))return {display:'0'+number.replace(/^0/,''),subscriber:number.slice(-7)}
 if(localAllowed&&!international&&/^\d{7,8}$/.test(number))return {display:number,subscriber:number}
}
export function normalizeLaoDraftPhone(value:string):string{return domesticPhone(contactDigits(value),true)?.display||''}
function parseDraftPhones(lines:string[],localAllowed:boolean){
 const candidates=new Map<string,string>();let invalid=false
 const label=/^(?:ເບີໂທ|ເບີຕິດຕໍ່|ເບີ(?=\s*[:：=]?\s*\+?(?:\d[\s().-]*){7})|เบอร์โทร|เบอร์(?=\s*[:：=]?\s*\+?(?:\d[\s().-]*){7})|phone\b|tel\b)\s*[:：=]?\s*(.*)$/iu
 for(const line of lines){
  const labelled=line.match(label)
  const value=labelled?labelled[1]!:line
  const compact=value.replace(/[\s().-]/gu,'')
  const exact=domesticPhone(value,!!labelled||localAllowed)
  if(exact){
   const earlier=candidates.get(exact.subscriber)
   // Same subscriber in 020/+856/local formats is one candidate.
   if(!earlier||earlier.length<exact.display.length)candidates.set(exact.subscriber,exact.display)
   continue
  }
  // Labelled multiple/invalid numbers must not use an old saved number.
  // A bare long numeric string during purchase is uncertain, not a phone.
  if(labelled||localAllowed&&/^\+?\d{7,15}$/.test(compact))invalid=true
 }
 const phones=[...candidates.values()]
 return {phone:!invalid&&phones.length===1?phones[0]!:'',phoneUncertain:invalid||phones.length>1}
}
function time(s:string){const n=Number(s);return Number.isFinite(n)&&n>0?n<1e11?n*1000:n:Date.parse(s)}
const branchClean=(x:string)=>normalize(x).replace(/^(?:ສາຂາ|สาขา|branch)\s*/iu,'').replace(/^(?:ບ້ານ|บ้าน|ban)\s*/iu,'').replace(/\s+/g,'')
const branchBare=(x:string)=>branchClean(x).replace(/\([^()]+\)$/u,'')
const districtKey=(x:string)=>normalize(x).replace(/^(?:ເມືອງ|เมือง|อำเภอ|district)\s*/iu,'').replace(/\s+/g,'')
const provinceKey=(x:string)=>normalize(x).replace(/^(?:ແຂວງ|แขวง|จังหวัด|province)\s*/iu,'').replace(/\s+/g,'')
// Thai spellings are aliases for comparison only. Official display names,
// district/province identities and branch IDs are never rewritten.
const hasThai=(x:string)=>/[ก-๙]/u.test(x)
function thaiLocality(x:string){
 let v=x.replace(/ຫຼ|ຫລ/g,'หล').replace(/ໜ/g,'หน').replace(/ໝ/g,'หม').replace(/ຍ/g,'ย').replace(/ຽ/g,'ีย')
 v=v.replace(/[\u0e81-\u0edb]/gu,c=>String.fromCharCode(c.charCodeAt(0)-0x80))
 v=v.normalize('NFKC').replace(/ํา/g,'ำ').replace(/[่้๊๋]/gu,'').replace(/\s+/g,'').replace(/(?<!เ)วียง/g,'เวียง').replace(/จันทน์/g,'จัน')
 const aliases:Record<string,string>={
  'นะคอนหลวง':'นครหลวง','นครหลวงเวียงจัน':'นครหลวง',
  'ไซเสดถา':'ไชเสดถา','ไชเชษฐา':'ไชเสดถา','ไชยเชษฐา':'ไชเสดถา','ไซเชษฐา':'ไชเสดถา',
  'ไซทานี':'ไชทานี','ไชธานี':'ไชทานี','ไซธานี':'ไชทานี',
 }
 v=aliases[v]||v
 return v.replace(/[คฅฆ]/gu,'ก').replace(/[ซ]/gu,'ช').replace(/[ธถ]/gu,'ท').replace(/[ศษ]/gu,'ส').replace(/[ณ]/gu,'น').replace(/[ฎ]/gu,'ด').replace(/[ฏ]/gu,'ต').replace(/[ญ]/gu,'ย')
}
function areaMatches(official:string,hint:string,kind:'district'|'province'){
 const key=kind==='district'?districtKey:provinceKey
 const a=key(official),b=key(hint)
 return a===b||hasThai(hint)&&!hasThai(official)&&thaiLocality(a)===thaiLocality(b)
}
export const matchesDraftProvince=(official:string,hint:string)=>areaMatches(official,hint,'province')
function inRegion(b:Branch,district:string,province:string){return (!district||!!b.district&&areaMatches(b.district,district,'district'))&&(!province||!!b.province&&areaMatches(b.province,province,'province'))}
export function branchVillage(b:Branch):string{
 return (b.address||'').match(/(?:^|\s)(?:ບ້ານ|บ้าน)\s*([^,;()]+?)(?=\s*(?:ເມືອງ|ແຂວງ|อำเภอ|เมือง|จังหวัด|แขวง)|[,;()]|$)/u)?.[1]?.trim()||''
}
function villageMatches(b:Branch,hint:string){
 const v=branchVillage(b)
 return !!v&&(branchClean(v)===branchClean(hint)||hasThai(hint)&&thaiLocality(branchClean(v))===thaiLocality(branchClean(hint)))
}
export function filterDraftVillage<T extends Branch>(branches:T[],hint:string):T[]{
 if(!hint)return branches
 const exact=branches.filter(b=>villageMatches(b,hint))
 if(exact.length)return exact
 const text=branchClean(hint),length=Array.from(text).length
 if(length<4||length>80||/[0-9]/.test(text))return []
 const compare=(x:string)=>hasThai(hint)?thaiLocality(x):x
 const villages=[...new Set(branches.map(branchVillage).filter(Boolean))]
 const ranked=villages.map(v=>({v,d:spellingDistance(compare(text),compare(branchClean(v)))})).filter(x=>x.d<=Math.min(3,length<13?2:3)&&x.d/length<=0.4).sort((a,b)=>a.d-b.d)
 const first=ranked[0],second=ranked[1]
 return first&&(!second||first.d<second.d)?branches.filter(b=>branchVillage(b)===first.v):[]
}
function exactBranches<T extends Branch>(branches:T[],hint:string):T[]{
 const value=branchClean(hint)
 if(!value)return []
 const code=branches.filter(b=>!!b.code&&normalize(b.code)===normalize(hint))
 if(code.length)return code
 const qualified=/\([^()]+\)$/u.test(value)
 const literal=(b:T)=>qualified?branchClean(b.name)===value:branchBare(b.name)===value||!!b.address&&branchClean(b.address)===value||branchClean(branchVillage(b))===value
 if(!hasThai(hint))return branches.filter(literal)
 return branches.filter(b=>literal(b)||(qualified?thaiLocality(branchClean(b.name))===thaiLocality(value):thaiLocality(branchBare(b.name))===thaiLocality(value)||!!b.address&&thaiLocality(branchClean(b.address))===thaiLocality(value)||villageMatches(b,hint)))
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
 const compared=(x:string)=>hasThai(hint)?thaiLocality(x):x
 return candidates.map(b=>({b,d:Math.min(spellingDistance(compared(value),compared(qualified?branchClean(b.name):branchBare(b.name))),b.address&&!qualified?spellingDistance(compared(value),compared(branchClean(b.address))):99)}))
 .filter(x=>x.d<=cutoff&&x.d/length<=0.4)
 .sort((a,b)=>a.d-b.d||a.b.id.localeCompare(b.b.id))
}
export type DraftRegion={district:string;province:string;provinceId?:string}
function knownRegion(b:Branch):b is Branch&{district:string;province:string}{
 return !!b.district?.trim()&&!!b.province?.trim()
}
// Resolve the district from exact official metadata, never a fuzzy village
// match across all of Laos. A branch code or unique exact qualified branch
// may establish the district itself; otherwise ask for the district first.
export function resolveDraftRegion<T extends Branch>(branches:T[],hint:string,district="",province=""):DraftRegion|undefined{
 const candidates=branches.filter(b=>knownRegion(b)&&inRegion(b,district,province))
 let regionCandidates= candidates.filter(b=>!!district||!!hint&&areaMatches(b.district||'',hint,'district'))
 if(!regionCandidates.length&&!district&&hint)regionCandidates=exactBranches(candidates,hint)
 const regions=new Map<string,DraftRegion>()
 for(const b of regionCandidates)if(knownRegion(b)){
  const key=JSON.stringify([provinceKey(b.province),districtKey(b.district)])
  regions.set(key,{district:b.district,province:b.province,provinceId:b.provinceId})
 }
 return regions.size===1?[...regions.values()][0]:undefined
}
export function rankDraftBranches<T extends Branch>(branches:T[],hint:string,district="",province=""):T[]{
 const regional=branches.filter(b=>inRegion(b,district,province))
 return scoreDraftBranches(regional,hint).slice(0,3).map(x=>x.b)
}
export function chooseDraftBranch<T extends Branch>(branches:T[],hint:string,district="",province="",village=""):T|undefined{
 const region=resolveDraftRegion(branches,hint,district,province)
 if(!region)return
 const regional=filterDraftVillage(branches.filter(b=>knownRegion(b)&&inRegion(b,region.district,region.province)),village)
 // District alone narrows the list; it cannot choose among multiple branches.
 if(!hint||areaMatches(region.district,hint,'district'))return regional.length===1?regional[0]:undefined
 const scores=scoreDraftBranches(regional,hint)
 const best=scores[0],next=scores[1]
 return best&&(!next||best.d<next.d)?best.b:undefined
}
const contactCorrection=/^(?:ຂໍປ່ຽນ|ປ່ຽນ|ຂໍແກ້|ແກ້|ขอเปลี่ยน|เปลี่ยน|ขอแก้|แก้ไข|change|correct)\s*(?=(?:ເບີໂທ|ເບີຕິດຕໍ່|ທີ່ຢູ່|ສາຂາ|ບ້ານ|ຊື່|เบอร์โทร|ที่อยู่|สาขา|บ้าน|ชื่อ|phone\b|address\b|branch\b|name\b))/imu
const stripContactCorrection=(message:string)=>message.split('\n').map(line=>line.replace(contactCorrection,'')).join('\n')
export function suggestChatOrder(messages:DraftMessage[],products:CatalogProduct[],now=Date.now(),cutoff=0,contextProductId=""){
 const sorted=messages.filter(m=>Number.isFinite(time(m.timestamp))).slice().sort((a,b)=>time(a.timestamp)-time(b.timestamp))
 const priorOrder=sorted.filter(m=>m.platform==='system'&&m.type==='order_created').at(-1)
 const after=Math.max(cutoff,priorOrder?time(priorOrder.timestamp):0,now-2*3600000)
 const recent=sorted.filter(m=>m.inbound===true&&['facebook','instagram','whatsapp'].includes(m.platform)&&m.type==='text'&&time(m.timestamp)>after&&time(m.timestamp)<=now+60000).slice(-12)
 if(recent.some(m=>/ບໍ່ເອົາ|ຍົກເລີກ|ไม่เอา|ยกเลิก|\bcancel\b/iu.test(m.message)))return null
 const lines=recent.flatMap(m=>contactLines(stripContactCorrection(m.message))).filter(line=>!/[?？]/u.test(line))
 const text=normalize(lines.join(' '))
 // Questions, negative/correction wording and multiple conflicting facts are
 // not a confirmed selection. Keep manual entry available.
 if(!lines.length||/ບໍ່ເອົາ|ຍົກເລີກ|ປ່ຽນ|ไม่เอา|ยกเลิก|เปลี่ยน|\bcancel\b|\bchange\b/iu.test(text))return null
 const purchaseRequested=lines.some(line=>/^(?:ຂໍສັ່ງ|ສັ່ງ|ເອົາ|ขอสั่ง|สั่ง|เอา|ซื้อ|i want\b|order\b|take\b)/iu.test(line)&&!/ແນວໃດ|ເທົ່າໃດ|ທໍ່ໃດ|ລາຄາ|วิธี|อย่างไร|เท่าไหร่|ราคา|how\b/iu.test(line))
 const requested=labelled(lines,'ສິນຄ້າ|สินค้า|product|sku')
 const found=products.filter(p=>requested.length?requested.some(x=>normalize(x)===normalize(p.name)||normalize(x)===normalize(p.code||'')):matches(text,p.name)||!!p.code&&matches(text,p.code))
 // A bare local subscriber can also be an answer to a staff phone question.
 const staffContactQuestion=sorted.filter(m=>m.inbound===false&&m.type==='text'&&time(m.timestamp)>after&&time(m.timestamp)<=now).at(-1)
 const askedPhone=!!staffContactQuestion&&/ເບີໂທ|ເບີຕິດຕໍ່|เบอร์โทร|เบอร์ติดต่อ|\b(?:phone|telephone|mobile number)\b/iu.test(staffContactQuestion.message)
 const askedBranch=!!staffContactQuestion&&/ສາຂາ|ທີ່ຢູ່|สาขา|ที่อยู่|\b(?:branch|address)\b/iu.test(staffContactQuestion.message)
 const name=unique([...contactLabel(lines,'ຊື່(?:ຜູ້ຮັບ)?|ชื่อ(?:ผู้รับ)?|receiver\\b|recipient\\b|name\\b'),...lines.filter(line=>/^(?:ທ້າວ|ນາງ|นาย|นาง)\s*[^\d:：=]{2,60}$/u.test(line))])
 const phoneEvidence=parseDraftPhones(lines,name.length===1||purchaseRequested||askedPhone)
 const {phone,phoneUncertain}=phoneEvidence
 const address=contactLabel(lines,'ທີ່ຢູ່|ที่อยู่|address\\b')
 const branch=unique([...contactLabel(lines,'ສາຂາ(?:ປາຍທາງ)?|สาขา(?:ปลายทาง)?|branch\\b'),...lines.flatMap(x=>x.match(/^FCS-[A-Z]+-\d+$/i)||[])])
 const districts=contactLabel(lines,'ເມືອງ|เมือง|อำเภอ|district\\b')
 const provinces=contactLabel(lines,'ແຂວງ|แขวง|จังหวัด|province\\b')
 const villages=unique([...lines,...address].filter(x=>/^(?:ບ້ານ|บ้าน)\s*[^\d:：=]+$/u.test(x)))
 if(!branch.length&&villages.length===1)branch.push(villages[0]!)
 else if(!branch.length&&villages.length>1)branch.push(...villages)
 // Shipping words establish location context even if the customer omits
 // "branch" or village. For a reply to a staff branch question, use a single
 // unlabelled, non-numeric candidate only; review remains mandatory.
 if(!branch.length){
  const destination=unique(lines.map(line=>line.match(/^(?:ສົ່ງໄປ|ຝາກໄປ|ຈັດສົ່ງໄປ|ส่งไป|ฝากไป|จัดส่งไป|ship to\b|deliver to\b)\s*[:：=]?\s*(.+)$/iu)?.[1]?.trim()||'').filter(x=>!/[\d?？]/u.test(x)))
  if(destination.length)branch.push(...destination)
  else if(askedBranch&&staffContactQuestion){
   const possible=unique(recent.filter(m=>time(m.timestamp)>time(staffContactQuestion.timestamp)).flatMap(m=>contactLines(m.message)).filter(line=>line.length>=3&&line.length<=80&&!/[\d?？:+]/u.test(line)&&!new RegExp(addressMarkers.source,'iu').test(line)&&!/^(?:ສະບາຍດີ|ຂອບໃຈ|ແມ່ນ|ໂດຍ|ສັ່ງ|ເອົາ|สวัสดี|ขอบคุณ|ใช่|สั่ง|เอา|hello|thank|yes)/iu.test(line)&&!products.some(p=>matches(normalize(line),p.name)||!!p.code&&matches(normalize(line),p.code))))
   if(possible.length===1)branch.push(possible[0]!)
  }
 }
 const addressUncertain=address.length>1||villages.length>1||districts.length>1||provinces.length>1
 const regionParts=lines.filter(x=>/^(?:ບ້ານ|บ้าน|ເມືອງ|เมือง|อำเภอ|ແຂວງ|แขวง|จังหวัด)\s*.+/u.test(x))
 const fullAddress=!addressUncertain?unique([...address,...regionParts]).join(' '):''
 const qty=unique([...labelled(lines,'ຈຳນວນ|จำนวน|qty|quantity'),...Array.from(text.matchAll(/(?:^|\s)(\d{1,3})\s*(?:ໂຕ|ຕົວ|ອັນ|ຊິ້ນ|ตัว|ชิ้น|pcs?)(?:\s|$)/giu),m=>m[1]!)])
 const product=found.length===1&&requested.length<=1?found[0]:!found.length&&!requested.length?products.find(p=>p.id===contextProductId):undefined
 const pick=(values:string[],explicit:string[])=>{const hits=values.filter(v=>explicit.length?explicit.some(x=>normalize(x)===normalize(v)):matches(text,v));return hits.length===1&&explicit.length<=1?hits[0]!:''}
 const colors=labelled(lines,'ສີ|สี|color')
 const sizes=labelled(lines,'ໄຊສ໌|ໄຊ|ເບີ|ຂະໜາດ|ไซซ์|ไซส์|ขนาด|size')
 const color=product?pick(options(product.colors),colors):''
 const size=product?pick(options(product.sizes),sizes):''
 const quantity=qty.length===1&&/^\d{1,3}$/.test(qty[0]!)&&Number(qty[0])>0?Number(qty[0]):0
 const hasEvidence=!!(product&&(found.length||color||size||quantity))||found.length>1||branch.length>0||address.length>0||!!phone||phoneUncertain||purchaseRequested||districts.length>0||provinces.length>0||name.length>0
 const result={productId:product?.id||'',productName:product?.name||'',color,size,quantity,name:name.length===1?name[0]!:'',phone,branch:branch.length===1?branch[0]!:'',district:districts.length===1?districts[0]!:'',province:provinces.length===1?provinces[0]!:'',regionUncertain:districts.length>1||provinces.length>1,address:fullAddress,addressUncertain,village:villages.length===1?villages[0]!:'',villageUncertain:villages.length>1,branchUncertain:branch.length>1,phoneUncertain,nameUncertain:name.length>1,productUncertain:found.length>1||requested.length>1,sourceId:recent.at(-1)?.id||'',sourceTime:recent.length?time(recent.at(-1)!.timestamp):0}
 // Separate explicit contact corrections from the old contact evidence.
 // Parse each correction segment on its own, preserving the original cart.
 // No new order draft solely for a contact change to a confirmed old bill.
 const correctionIndexes=recent.flatMap((m,i)=>contactCorrection.test(m.message)?[i]:[])
 if(correctionIndexes.length&&priorOrder&&!purchaseRequested&&!found.length)return null
 let corrected=false
 for(let n=0;n<correctionIndexes.length;n++){
  const slice=recent.slice(correctionIndexes[n],correctionIndexes[n+1]??recent.length).map(m=>({...m,message:stripContactCorrection(m.message)}))
  const d=suggestChatOrder(slice,[],now)
  const target=contactLines(slice[0]?.message||'')[0]||''
  const changePhone=/^(?:ເບີໂທ|ເບີຕິດຕໍ່|เบอร์โทร|phone\b)/iu.test(target)
  const changeName=/^(?:ຊື່|ชื่อ|name\b)/iu.test(target)
  const changeLocation=/^(?:ທີ່ຢູ່|ສາຂາ|ບ້ານ|ที่อยู่|สาขา|บ้าน|address\b|branch\b)/iu.test(target)
  if(changePhone||d?.phone||d?.phoneUncertain){result.phone=d?.phone||'';result.phoneUncertain=!d?.phone||!!d.phoneUncertain;corrected=true}
  if(changeName||d?.name||d?.nameUncertain){result.name=d?.name||'';result.nameUncertain=!d?.name||!!d.nameUncertain;corrected=true}
  if(changeLocation||d?.address||d?.addressUncertain||d?.branch||d?.branchUncertain||d?.district||d?.province||d?.regionUncertain){
   Object.assign(result,{address:d?.address||'',village:d?.village||'',villageUncertain:!!d?.villageUncertain,addressUncertain:!!d?.addressUncertain||!d?.address&&!d?.branch&&!d?.district&&!d?.province,branch:d?.branch||'',branchUncertain:!!d?.branchUncertain,district:d?.district||'',province:d?.province||'',regionUncertain:!!d?.regionUncertain});corrected=true
  }
 }
 return hasEvidence||corrected?result:null
}

// Used only on the not-yet-reviewed inbound messages of an already-open
// draft. Staff clicks Apply; no product/quantity or shipment is changed.
export function suggestDraftContactUpdate(messages:DraftMessage[],now=Date.now()){
 const candidate=suggestChatOrder(messages,[],now)
 return candidate&&(candidate.phone||candidate.phoneUncertain||candidate.name||candidate.nameUncertain||candidate.address||candidate.addressUncertain||candidate.branch||candidate.branchUncertain||candidate.district||candidate.province||candidate.regionUncertain)?candidate:null
}
