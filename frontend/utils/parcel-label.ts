import JsBarcode from 'jsbarcode'

export interface ParcelLabel {
  code: string
  codeKind: 'carrier' | 'order'
  carrier: string
  recipient: string
  phone: string
  destination: string
  sender: string
  origin: string
  contents: string
  cod: string
  reference?: string
}

export function validCarrierTracking(value: unknown): value is string {
  return typeof value === 'string' && /^\d{8,30}$/.test(value)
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
export function uniqueLabels(labels: ParcelLabel[]): ParcelLabel[] {
  return [...new Map(labels.map(label => [label.codeKind + ':' + label.carrier + ':' + label.code, label])).values()]
}
export function labelDocument(labels: ParcelLabel[], paper: 'thermal' | 'a4' = 'thermal'): string {
  const items = uniqueLabels(labels)
  if (!items.length || items.length > 100) throw new Error('Select 1–100 parcels')
  const cards = items.map(label => {
    if (label.codeKind === 'carrier' && !validCarrierTracking(label.code)) throw new Error('Unverified tracking')
    return `<article class="label"><header><strong>PACKDEE</strong><span>ໃບຕິດພັດສະດຸ / PACKING LABEL</span></header>
      <div class="carrier">${escape(label.carrier)}</div>
      <div class="barcode">${barcodeSvg(label.code)}</div><div class="code">${escape(label.code)}</div>
      <div class="kind">${label.codeKind === 'carrier' ? 'Tracking · ເລກພັດສະດຸ' : 'Order ID · ລະຫັດພາຍໃນ (ບໍ່ແມ່ນ Tracking)'}</div>
      <section><small>ປາຍທາງ / TO</small><strong>${escape(label.recipient)}</strong><b class="phone">${escape(label.phone)}</b><div>${escape(label.destination)}</div></section>
      <section><small>ຕົ້ນທາງ / FROM</small><b>${escape(label.sender)}</b><div>${escape(label.origin)}</div></section>
      <section><small>COD / ຍອດເກັບ</small><b class="cod">${escape(label.cod)}</b></section>
      <footer><small>ສິນຄ້າ / Contents</small><div>${escape(label.contents.length>120?label.contents.slice(0,117)+'…':label.contents)}</div><small>${escape(label.reference)}</small><small>Packdee label · ບໍ່ແມ່ນໃບຝາກທາງການຂອງຂົນສົ່ງ</small></footer></article>`
  }).join('')
  return `<!doctype html><html lang="lo"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Packdee · Print labels</title><style>
  *{box-sizing:border-box}body{margin:0;color:#111;background:#eceef2;font:12px/1.3 system-ui,'Noto Sans Lao',sans-serif} .toolbar{position:sticky;top:0;background:white;display:flex;align-items:center;gap:12px;padding:12px;z-index:1;flex-wrap:wrap}button{font:inherit;padding:10px 20px;border:1px solid #777;border-radius:8px;background:white}#print{background:#1655b4;color:white;border-color:#1655b4} main{display:grid;gap:12px;justify-content:center;padding:12px}.label{background:white;width:100mm;max-width:100vw;min-height:150mm;padding:3mm;display:flex;flex-direction:column;gap:1mm;border:1px solid #111;overflow-wrap:anywhere;break-inside:avoid}header{display:flex;justify-content:space-between;align-items:center;gap:5px;border-bottom:1px solid #111;padding-bottom:1mm}header strong{font-size:16px}header span,.kind,small{font-size:10px}.carrier{font-weight:700;font-size:15px;text-align:center}.barcode svg{width:100%;height:18mm;display:block}.code{text-align:center;font:700 16px monospace}.kind{text-align:center}section{border-top:1px solid #111;padding-top:1mm;display:grid;gap:.5mm}section strong,.phone,.cod{font-size:17px}footer{border-top:1px solid #111;padding-top:1mm;display:grid;gap:.5mm}small{display:block}.toolbar p{margin:0}@page{size:${paper==='a4'?'A4':'100mm 150mm'};margin:0}@media print{body{background:#fff} .toolbar{display:none}main{display:block;padding:0}.label{width:100mm;max-width:none;min-height:0;height:auto;margin:0;border:0;break-after:page;page-break-after:always}.label:last-child{break-after:auto;page-break-after:auto}}
  </style><style id="page-size"></style></head><body><div class="toolbar"><button id="print" type="button">ພິມ / Print (${items.length})</button><button id="print-a4" type="button">A4</button><p>100 × 150 mm · ເລືອກຂະໜາດເຈ້ຍໃນ Printer, Scale 100%</p><p id="print-warning" role="alert"></p></div><main>${cards}</main></body></html>`
}
export function openParcelLabels(labels: ParcelLabel[], paper: 'thermal' | 'a4' = 'thermal'): boolean {
  const html = labelDocument(labels, paper)
  const win = window.open('', '_blank')
  if (!win) return false
  win.opener = null
  win.document.open()
  win.document.write(html)
  win.document.close()
  const print = (format: 'thermal'|'a4') => {
    const override = win.document.getElementById('page-size')
    const warning = win.document.getElementById('print-warning')
    if (!override || !warning) { win.print();return }
    // Do not cut off a recipient/address when the label exceeds the selected paper.
    const limit = format==='a4' ? 2.97 : 1.5
    const oversized = [...win.document.querySelectorAll('article.label')].some(el => {
      const rect=el.getBoundingClientRect()
      return rect.height > rect.width*limit+2
    })
    if (oversized) { warning.textContent='ຂໍ້ມູນຍາວເກີນເຈ້ຍ · Label exceeds paper. Choose A4 or shorten nonessential contents.';return }
    warning.textContent=''
    override.textContent = format==='a4' ? '@page{size:A4;margin:0}' : '@page{size:100mm 150mm;margin:0}'
    win.print()
  }
  win.document.getElementById('print')?.addEventListener('click', () => print(paper))
  win.document.getElementById('print-a4')?.addEventListener('click', () => print('a4'))
  return true
}
