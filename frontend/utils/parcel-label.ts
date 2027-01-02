import JsBarcode from 'jsbarcode'
import type {Order,OrderItem} from '../types/automation'
import type {CarrierBill} from './unified-bills'
import {makeParcelPDF,type LabelPaper} from './parcel-label-pdf'

export interface ParcelLabel {
  code: string
  codeKind: 'carrier' | 'order'
  carrier: string
  recipient: string
  phone: string
  destination: string
  sender: string
  senderPhone?: string
  origin: string
  contents: string
  packingItems?: string[]
  cod: string
  serviceFee?: string
  feeNote?: string
  estimatedTotal?: string
  reference?: string
}

// Packing labels keep the exact SKU variants and quantities, never truncate them.
export function labelPackingItems(items: readonly Pick<OrderItem,'productName'|'color'|'size'|'quantity'>[] = []): string[] {
  return items.filter(i=>i.productName?.trim()&&Number.isSafeInteger(i.quantity)&&i.quantity>0)
    .map(i=>[i.productName,i.color,i.size].filter(v=>v?.trim()).join(' · ')+' × '+i.quantity)
}
// Only enrich carrier bills with their exact linked local sale. A replacement
// parcel contains its saved allocation, not all the products in the parent.
export function carrierLabelPackingItems(parcel: Pick<CarrierBill,'linkedOrderId'|'trackingId'|'requestedOnly'|'statusOnly'|'billSource'|'parentTracking'|'associationKind'|'allocations'|'_id'>, orders:readonly Order[]): string[] {
  if(!parcel.linkedOrderId||!validCarrierTracking(parcel.trackingId)||parcel.requestedOnly||parcel.statusOnly)return []
  const order=orders.find(o=>o.id===parcel.linkedOrderId&&o.deliveryCourier==='Anousith Express'&&o.carrierSyncState==='synced'&&o.origin!=='carrier_import')
  if(!order||!order.items?.length)return []
  if(parcel.billSource==='carrier_replacement'){
    if(!validCarrierTracking(parcel.parentTracking)||parcel.parentTracking!==order.deliveryTracking||parcel.trackingId===parcel.parentTracking||!['redispatch','carrier_rekey'].includes(parcel.associationKind||'')||!parcel.allocations?.length)return []
    const seen=new Set<string>(),items:OrderItem[]=[]
    for(const allocation of parcel.allocations){
      const item=order.items.find(i=>i.id===allocation.orderItemId)
      if(!item||seen.has(item.id)||!Number.isSafeInteger(allocation.quantity)||allocation.quantity<=0||allocation.quantity>item.quantity)return []
      seen.add(item.id);items.push({...item,quantity:allocation.quantity})
    }
    return labelPackingItems(items)
  }
  if(parcel.trackingId!==order.deliveryTracking||parcel._id==null||!order.carrierParcelId||String(parcel._id)!==order.carrierParcelId)return []
  return labelPackingItems(order.items)
}

export function validCarrierTracking(value: unknown): value is string {
  return typeof value === 'string' && /^\d{8,30}$/.test(value)
}

// Anousith labels must never fall back to the merchant order barcode.
export function requiresAnousithTracking(carrier: unknown): boolean {
  return typeof carrier==='string'&&/^(anousith(?: express)?|ອານຸສິດ)$/i.test(carrier.trim())
}

export function eligibleCarrierLabel(p:{trackingId?:string;receiverName?:string;receiverPhone?:string;itemStatus?:string;isBackward?:number|null;requestedOnly?:boolean;statusOnly?:boolean}): boolean {
  return !p.requestedOnly&&!p.statusOnly&&validCarrierTracking(p.trackingId)&&!!p.receiverName&&!!p.receiverPhone&&!!p.itemStatus&&!p.itemStatus.includes('BACKWARD')&&p.isBackward!==1&&!['CANCELLED','COMPLETED'].includes(p.itemStatus)
}

export function barcodeSvg(code: string): string {
  if (!/^[\x20-\x7E]{1,40}$/.test(code)) throw new Error('Invalid barcode identifier')
  const output: { encodings?: { data: string }[] } = {}
  JsBarcode(output as unknown as SVGElement, code, { format: 'CODE128', displayValue: false })
  const bits = output.encodings?.map(e => e.data).join('') || ''
  if (!/^[01]+$/.test(bits)) throw new Error('Barcode encoding failed')
  const bars = [...bits.matchAll(/1+/g)].map(m => `<rect x="${m.index! + 10}" y="0" width="${m[0].length}" height="72"/>`).join('')
  return `<svg xmlns="http://www.w3.org/2000/svg" role="img" aria-label="Code 128" viewBox="0 0 ${bits.length + 20} 72" preserveAspectRatio="none" shape-rendering="crispEdges"><rect width="100%" height="72" fill="white"/><g fill="black">${bars}</g></svg>`
}

const escape = (v: string | undefined) => String(v || '—').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]!))
// Keep the complete address while dropping repeated route components.
export function compactAddress(...values: (string | undefined)[]): string {
  const parts=values.flatMap(v=>String(v||'').split(/\s*[·,]\s*/)).map(v=>v.trim()).filter(Boolean)
  const normalize=(v:string)=>v.normalize('NFC').replace(/\s+/g,'').toLowerCase()
  const result:string[]=[]
  for(const part of parts){
    const n=normalize(part)
    if(result.some(previous=>normalize(previous)===n ||
      [...previous.matchAll(/\(([^)]+)\)/g)].some(m=>normalize(m[1]||'')===n)))continue
    result.push(part)
  }
  return result.join(' · ')
}
// In a detail sheet the branch has already been displayed in the route.
export function addressAfterRoute(route?:string,address?:string):string{
 const full=compactAddress(route,address)
 const prefix=compactAddress(route)
 return prefix&&full===prefix?'':prefix&&full.startsWith(prefix+' · ')?full.slice(prefix.length+3):full
}
export function uniqueLabels(labels: ParcelLabel[]): ParcelLabel[] {
  return [...new Map(labels.map(label => [label.codeKind + ':' + label.carrier + ':' + label.code, label])).values()]
}
export function labelDocument(labels: ParcelLabel[], paper: 'thermal' | 'a4' = 'thermal'): string {
  const items = uniqueLabels(labels)
  if (!items.length || items.length > 100) throw new Error('Select 1–100 parcels')
  const cards = items.map(label => {
    if ((requiresAnousithTracking(label.carrier) && label.codeKind !== 'carrier') || (label.codeKind === 'carrier' && !validCarrierTracking(label.code))) throw new Error('Unverified tracking')
    return `<article class="label"><header><strong>PACKDEE</strong><span>ໃບຕິດພັດສະດຸ</span></header>
      <div class="carrier">${escape(label.carrier)}</div>
      <section class="parcel-contents"><small>ຊື່ພັດສະດຸ</small><b>${label.packingItems?.length?label.packingItems.map(item=>'<span class="packing-item">'+escape(item)+'</span>').join(''):escape(label.contents)}</b>${!requiresAnousithTracking(label.carrier)&&label.reference&&label.reference!==label.code?'<small>'+escape(label.reference)+'</small>':''}</section>
      <section class="label-route"><div><small>ຕົ້ນທາງ</small><b>${escape(compactAddress(label.origin))}</b></div><div><small>ປາຍທາງ</small><b>${escape(compactAddress(label.destination))}</b></div></section>
      <section class="label-people"><div><small>ຈາກ</small><b>${escape(label.sender)}</b>${label.senderPhone?'<div>'+escape(label.senderPhone)+'</div>':''}</div><div><small>ເຖິງ</small><strong>${escape(label.recipient)}</strong><b class="phone">${escape(label.phone)}</b></div></section>
      <section class="label-charges"><div><small>ຄ່າຂົນສົ່ງ</small><b>${escape(label.serviceFee)}</b>${label.feeNote?'<small>'+escape(label.feeNote)+'</small>':''}</div><div><small>COD</small><b class="cod">${escape(label.cod)}</b></div></section>
      ${label.estimatedTotal?'<section class="label-estimate"><small>ຍອດຄາດຄະເນປາຍທາງ</small><b>'+escape(label.estimatedTotal)+'</b></section>':''}
      <div class="barcode">${barcodeSvg(label.code)}</div><div class="code">${escape(label.code)}</div>
      <div class="kind">${label.codeKind === 'carrier' ? 'Tracking' : 'Order ID (ບໍ່ແມ່ນ Tracking)'}</div>
      <footer><small>ໃບຕິດພັດສະດຸຂອງຮ້ານ · ບໍ່ແມ່ນໃບຝາກທາງການ</small></footer></article>`
  }).join('')
  return `<!doctype html><html lang="lo"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Packdee · Print labels</title><style>
  *{box-sizing:border-box}body{margin:0;color:#111;background:#eceef2;font:12px/1.45 'Noto Sans Lao','Noto Sans Thai',Inter,system-ui,sans-serif} .toolbar{position:sticky;top:0;background:white;display:flex;align-items:center;gap:12px;padding:12px;z-index:1;flex-wrap:wrap}button{font:inherit;padding:10px 20px;border:1px solid #777;border-radius:8px;background:white}#print{background:#1655b4;color:white;border-color:#1655b4} main{display:grid;gap:12px;justify-content:center;padding:12px}.label{background:white;width:100mm;max-width:100vw;min-height:150mm;padding:4mm;display:flex;flex-direction:column;gap:1mm;border:1px solid #111;overflow-wrap:anywhere;break-inside:avoid}header{display:flex;justify-content:space-between;align-items:center;gap:5px;border-bottom:1px solid #111;padding-bottom:1mm}header strong{font-size:16px}header span,.kind,small{font-size:10px}.carrier{font-weight:700;font-size:15px;text-align:center}.barcode svg{width:100%;height:20mm;display:block}.code{text-align:center;font:700 16px/1.4 'Noto Sans Lao','Noto Sans Thai',Inter,system-ui,sans-serif}.kind{text-align:center}section{border-top:1px solid #111;padding-top:1mm;display:grid;gap:.5mm}section strong,.phone,.cod{font-size:16px}footer{border-top:1px solid #111;padding-top:1mm;display:grid;gap:.5mm}.label-route,.label-people,.label-charges{grid-template-columns:1fr 1fr;gap:2mm}.label-route>div,.label-people>div,.label-charges>div{min-width:0;display:grid;align-content:start;gap:.5mm}.label-route>div+div,.label-people>div+div,.label-charges>div+div{padding-left:2mm;border-left:1px solid #aaa}.packing-item{display:block;line-height:1.35}.packing-item+.packing-item{margin-top:1mm}.label-estimate{text-align:right}.label-route b{font-size:12px}small{display:block}.toolbar p{margin:0}@page{size:${paper==='a4'?'A4':'100mm 150mm'};margin:0}@media print{body{background:#fff} .toolbar{display:none}main{display:block;padding:0}.label{width:100mm;max-width:none;min-height:0;height:auto;margin:0;border:0;break-after:page;page-break-after:always}.label:last-child{break-after:auto;page-break-after:auto}}
  </style><style id="page-size"></style></head><body><div class="toolbar"><select id="paper-size" aria-label="ຂະໜາດເຈ້ຍ"><option value="thermal"${paper==='thermal'?' selected':''}>100 × 150 mm</option><option value="a4"${paper==='a4'?' selected':''}>A4</option></select><button id="print" type="button">ສ້າງ PDF (${items.length})</button><button id="close-print" type="button">ປິດ</button><div id="pdf-actions" hidden><a id="pdf-open" target="_blank" rel="noopener noreferrer">ເປີດ PDF</a><a id="pdf-save" download>ດາວໂຫຼດ PDF</a><button id="pdf-share" type="button" hidden>ແຊຣ໌</button></div><p id="print-warning" role="status" aria-live="polite"></p></div><main>${cards}</main></body></html>`
}
export function closeParcelLabels(){if(typeof document!=='undefined'){const root=document.getElementById('packdee-label-print');root?.dispatchEvent(new Event('packdee:dispose'));root?.remove()}}
export function openParcelLabels(labels: ParcelLabel[], paper: 'thermal' | 'a4' = 'thermal'): boolean {
  // In-page preview: no popup blocker, no hidden Vuetify overlay, also works in installed PWA.
  const html = labelDocument(labels, paper)
  closeParcelLabels()
  const parsed = new DOMParser().parseFromString(html, 'text/html')
  const root = document.createElement('div')
  root.id = 'packdee-label-print'
  root.setAttribute('role','dialog')
  root.setAttribute('aria-modal','true')
  root.setAttribute('aria-label','Print parcel labels')
  const style = document.createElement('style')
  style.textContent = `
    #packdee-label-print{position:fixed;inset:0;z-index:99999;overflow:auto;color:#111;background:#eceef2;font:12px/1.45 var(--font-family,'Noto Sans Lao','Noto Sans Thai',Inter,system-ui,sans-serif)}
    #packdee-label-print *{box-sizing:border-box}
    #packdee-label-print .toolbar{position:sticky;top:0;background:white;display:flex;align-items:center;gap:8px;padding:12px;z-index:1;flex-wrap:wrap}
    #packdee-label-print button,#packdee-label-print select,#packdee-label-print #pdf-actions a{font:inherit;min-height:44px;padding:10px 16px;border:1px solid #b9c1cf;border-radius:8px;background:white;color:#111;text-decoration:none;display:inline-flex;align-items:center;justify-content:center;cursor:pointer}#packdee-label-print button:disabled{opacity:.5;cursor:wait}#packdee-label-print [hidden]{display:none!important}#packdee-label-print #pdf-actions{display:flex;gap:8px;flex-wrap:wrap}#packdee-label-print #pdf-open{background:#1655b4;color:white;border-color:#1655b4}
    #packdee-label-print #print{background:#1655b4;color:white;border-color:#1655b4}
    #packdee-label-print main{display:grid;gap:12px;justify-content:center;padding:8px}
    #packdee-label-print .label{background:white;width:min(100mm,calc(100vw - 16px));max-width:100vw;min-height:150mm;padding:4mm;display:flex;flex-direction:column;gap:1mm;border:1px solid #111;overflow-wrap:anywhere;break-inside:avoid}
    #packdee-label-print header{display:flex;justify-content:space-between;align-items:center;gap:5px;border-bottom:1px solid #111;padding-bottom:1mm}
    #packdee-label-print header strong{font-size:16px}#packdee-label-print header span,#packdee-label-print .kind,#packdee-label-print small{font-size:10px}
    #packdee-label-print .carrier{font-weight:700;font-size:15px;text-align:center}#packdee-label-print .barcode svg{width:100%;height:20mm;display:block}
    #packdee-label-print .code{text-align:center;font:700 16px/1.4 var(--font-family,'Noto Sans Lao','Noto Sans Thai',Inter,system-ui,sans-serif);font-variant-numeric:tabular-nums}#packdee-label-print .kind{text-align:center}
    #packdee-label-print section,#packdee-label-print footer{border-top:1px solid #111;padding-top:1mm;display:grid;gap:.5mm}
    #packdee-label-print section strong,#packdee-label-print .phone,#packdee-label-print .cod{font-size:16px}
    #packdee-label-print :is(.label-route,.label-people,.label-charges){grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:2mm}
    #packdee-label-print :is(.label-route,.label-people,.label-charges)>div{min-width:0;display:grid;gap:.5mm;align-content:start}
    #packdee-label-print :is(.label-route,.label-people,.label-charges)>div+div{border-left:1px solid #aaa;padding-left:2mm}
    #packdee-label-print .label-route b{font-size:12px}
    #packdee-label-print .packing-item{display:block;line-height:1.35}#packdee-label-print .packing-item+.packing-item{margin-top:1mm}
    #packdee-label-print .label-estimate{text-align:right}#packdee-label-print .label-estimate b{font-size:16px}
    #packdee-label-print .barcode{margin-top:2mm}
    #packdee-label-print .label-people strong,#packdee-label-print .phone{font-size:14px}
    #packdee-label-print small{display:block}#packdee-label-print .toolbar p{margin:0}
    @media print{
      html,body{margin:0!important;padding:0!important;background:#fff!important;overflow:visible!important;height:auto!important}
      body > *:not(#packdee-label-print){display:none!important}
      #packdee-label-print{position:static!important;inset:auto!important;display:block!important;overflow:visible!important;background:white!important}
      #packdee-label-print,#packdee-label-print *{visibility:visible!important}
      #packdee-label-print .toolbar{display:none!important}
      #packdee-label-print header{display:flex!important}
      #packdee-label-print main{display:block!important;padding:0!important;margin:0!important}
      #packdee-label-print .label{width:100mm!important;max-width:none!important;min-height:0!important;height:auto!important;margin:0!important;border:0!important;break-after:page;page-break-after:always}
      #packdee-label-print .label:last-child{break-after:auto;page-break-after:auto}
    }
  `
  root.append(style,...Array.from(parsed.body.children).map(el=>document.importNode(el,true)))
  document.body.append(root)
  const previous=document.activeElement as HTMLElement|null
  let pdfUrl='',pdfFile:File|undefined,busy=false,disposed=false
  const revoke=()=>{if(pdfUrl)URL.revokeObjectURL(pdfUrl);pdfUrl='';pdfFile=undefined}
  root.addEventListener('packdee:dispose',()=>{disposed=true;revoke()},{once:true})
  const close=()=>{closeParcelLabels();previous?.focus()}
  const generate=async(format:LabelPaper)=>{
    if(busy||disposed)return
    busy=true;root.setAttribute('aria-busy','true');revoke()
    const warning=root.querySelector<HTMLElement>('#print-warning')!
    const actions=root.querySelector<HTMLElement>('#pdf-actions')!
    const buttons=Array.from(root.querySelectorAll<HTMLButtonElement|HTMLSelectElement>('#print,#paper-size'))
    buttons.forEach(b=>b.disabled=true);actions.hidden=true
    warning.textContent='ກຳລັງສ້າງ PDF...'
    try{
      const articles=Array.from(root.querySelectorAll<HTMLElement>('article.label'))
      const bytes=await makeParcelPDF(articles,format,(done,total)=>{warning.textContent=`ກຳລັງສ້າງ PDF ${done}/${total}`},()=>disposed||!root.isConnected)
      if(disposed||!root.isConnected)return
      // Copy to a plain ArrayBuffer for browser File/Blob compatibility.
      const buffer=new Uint8Array(bytes.length);buffer.set(bytes)
      pdfFile=new File([buffer.buffer],`Packdee-labels-${format}-${articles.length}.pdf`,{type:'application/pdf'})
      pdfUrl=URL.createObjectURL(pdfFile)
      const open=root.querySelector<HTMLAnchorElement>('#pdf-open')!
      const save=root.querySelector<HTMLAnchorElement>('#pdf-save')!
      open.href=pdfUrl;save.href=pdfUrl;save.download=pdfFile.name
      let canShare=false
      try{canShare=!!(navigator.canShare?.({files:[pdfFile]})&&navigator.share)}catch{}
      root.querySelector<HTMLButtonElement>('#pdf-share')!.hidden=!canShare
      actions.hidden=false;warning.textContent=`PDF ພ້ອມແລ້ວ · ${articles.length} ໜ້າ`
      open.focus()
    }catch(error){
      if(!disposed)warning.textContent=error instanceof Error&&error.message==='LABEL_TOO_LONG'?'ຂໍ້ມູນຍາວເກີນເຈ້ຍ ລອງເລືອກ PDF A4.':'ສ້າງ PDF ບໍ່ສຳເລັດ ກະລຸນາລອງໃໝ່.'
    }finally{
      busy=false;root.removeAttribute('aria-busy');buttons.forEach(b=>b.disabled=false)
    }
  }
  const paperSelect=root.querySelector<HTMLSelectElement>('#paper-size')!
  root.querySelector('#print')?.addEventListener('click',()=>void generate(paperSelect.value==='a4'?'a4':'thermal'))
  paperSelect.addEventListener('change',()=>{revoke();root.querySelector<HTMLElement>('#pdf-actions')!.hidden=true;root.querySelector<HTMLElement>('#print-warning')!.textContent=''})
  root.querySelector('#pdf-share')?.addEventListener('click',()=>{if(pdfFile&&navigator.share)void navigator.share({files:[pdfFile],title:'Packdee parcel labels'}).catch(()=>{})})
  root.querySelector('#close-print')?.addEventListener('click', close)
  root.addEventListener('keydown',event=>{if(event.key==='Escape')close()})
  root.querySelector<HTMLElement>('#print')?.focus()
  return true
}
