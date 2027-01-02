import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import {createRequire} from 'node:module'
import ts from 'typescript'
import {BitArray,Code128Reader} from '@zxing/library'
const require=createRequire(import.meta.url)
const pdfExports={}
new Function('exports','require',ts.transpileModule(readFileSync(new URL('../utils/parcel-label-pdf.ts',import.meta.url),'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022,esModuleInterop:true}}).outputText)(pdfExports,require)
const exports={}
new Function('exports','require',ts.transpileModule(readFileSync(new URL('../utils/parcel-label.ts',import.meta.url),'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022,esModuleInterop:true}}).outputText)(exports,id=>id==='./parcel-label-pdf'?pdfExports:require(id))
const {barcodeSvg,labelDocument,uniqueLabels,validCarrierTracking,openParcelLabels,compactAddress,eligibleCarrierLabel,addressAfterRoute}=exports
// Decode the actual SVG bars with an independent Code128 reader, including quiet zones.
for(const code of ['1234567890123','00000123456789','ORD-20261231-QA-0001']){
 const svg=barcodeSvg(code)
 const width=Number(svg.match(/viewBox="0 0 (\d+) 72"/)[1])
 const row=new BitArray(width*3)
 for(const m of svg.matchAll(/<rect x="(\d+)" y="0" width="(\d+)" height="72"\/>/g)){
   for(let i=Number(m[1])*3;i<(Number(m[1])+Number(m[2]))*3;i++)row.set(i)
 }
 assert.equal(new Code128Reader().decodeRow(0,row).getText(),code)
}
assert.equal(validCarrierTracking('QA-TRACKING'),false)
const carrier={trackingId:'1234567890123',receiverName:'QA',receiverPhone:'02000000000',itemStatus:'REQUESTED',isBackward:null}
assert.equal(eligibleCarrierLabel(carrier),true)
for(const patch of [{requestedOnly:true},{statusOnly:true},{isBackward:1},{itemStatus:'COMPLETED'},{itemStatus:'CANCELLED'},{itemStatus:'TRANSIT_TO_ORIGIN_BRANCH_BACKWARD'},{receiverPhone:''},{trackingId:'fake'}])assert.equal(eligibleCarrierLabel({...carrier,...patch}),false)
assert.throws(()=>barcodeSvg('ບິນ'))
const label={code:'1234567890123',codeKind:'carrier',carrier:'Anousith Express',recipient:'<script>alert(1)</script>',phone:'00000000',destination:'QA branch',sender:'QA Shop',origin:'QA origin',contents:'QA shirt × 1',cod:'112,000 LAK',reference:'QA order'}
const second={...label,code:'1234567890124',recipient:'Second test'}
assert.equal(uniqueLabels([label,label,second]).length,2)
const html=labelDocument([label,label,second])
assert.equal((html.match(/<article class="label">/g)||[]).length,2)
assert.match(html,/ສ້າງ PDF \(2\)/)
assert.match(html,/size:100mm 150mm/)
assert.match(html,/page-break-after:always/)
assert.match(html,/&lt;script&gt;/)
assert.doesNotMatch(html,/<script>/)
assert.throws(()=>labelDocument([{...label,code:'NOT-VERIFIED'}]))
assert.throws(()=>labelDocument([{...label,codeKind:'order',code:'ORD-QA-1'}]),/Unverified tracking/)
assert.throws(()=>labelDocument([label,{...label,carrier:'Anousith Express',codeKind:'order',code:'ORD-QA-1'}]),/Unverified tracking/)
assert.throws(()=>labelDocument([{...label,codeKind:'order',code:'1234567890123'}]),/Unverified tracking/)
assert.match(labelDocument([{...label,carrier:'Own Delivery',codeKind:'order',code:'ORD-QA-1'}]),/Order ID/)
assert.doesNotMatch(html,/QA order/)
assert.throws(()=>labelDocument([{...label,carrier:' anousith express ',codeKind:'order',code:'ORD-QA-1'}]),/Unverified tracking/)
assert.match(labelDocument([label],'a4'),/size:A4/)
const implementation=readFileSync(new URL('../utils/parcel-label.ts',import.meta.url),'utf8')
assert.match(implementation,/document.body.append\(root\)/)
assert.match(implementation,/body > \*:not\(#packdee-label-print\)/)
assert.doesNotMatch(implementation,/window.print\(\)/)
assert.match(implementation,/URL.createObjectURL\(pdfFile\)/)
assert.match(implementation,/navigator.share/)
assert.match(implementation,/var\(--font-family/)
const [w,h]=pdfExports.parcelPdfPageSize('thermal');assert.ok(Math.abs(w-283.4646)<.001);assert.ok(Math.abs(h-425.1969)<.001)
const [aw,ah]=pdfExports.parcelPdfPageSize('a4');assert.ok(Math.abs(aw-595.2756)<.001);assert.ok(Math.abs(ah-841.8898)<.001)
assert.doesNotMatch(implementation,/window.open\(/)
assert.match(implementation,/LABEL_TOO_LONG/)
assert.match(implementation,/paper-size/)
assert.doesNotMatch(html,/id="print-a4"/)
assert.equal(compactAddress("ສາຂາ A(ເມືອງ B)","ສາຂາ A(ເມືອງ B) · ເມືອງ B · ບ້ານ C"),"ສາຂາ A(ເມືອງ B) · ບ້ານ C")
assert.equal(compactAddress("A","A, B, A"),"A · B")
console.log('PASS independent ZXing Code128 decode; deduplicated and escaped one-label-per-page batch; in-page PDF file delivery, app font and exact paper sizes')

assert.equal(addressAfterRoute('ສາຂາ A(ເມືອງ B)','ສາຂາ A(ເມືອງ B) · ເມືອງ B · ບ້ານ C'),'ບ້ານ C')
assert.equal(addressAfterRoute('A','A'),'')

const {labelPackingItems,carrierLabelPackingItems}=exports
const localOrder={id:'local-order',origin:'manual',deliveryCourier:'Anousith Express',carrierSyncState:'synced',deliveryTracking:'1234567890123',carrierParcelId:'1',items:[{id:'i1',productName:'Shirt',color:'ສີດຳ',size:'M',quantity:2},{id:'i2',productName:'Shirt',color:'ສີຂາວ',size:'L',quantity:1}]}
const original={_id:'1',trackingId:localOrder.deliveryTracking,linkedOrderId:localOrder.id,billSource:'packdee_booked'}
assert.deepEqual(labelPackingItems(localOrder.items),['Shirt · ສີດຳ · M × 2','Shirt · ສີຂາວ · L × 1'])
assert.deepEqual(carrierLabelPackingItems(original,[localOrder]),labelPackingItems(localOrder.items))
for(const patch of [{_id:'2'},{_id:undefined},{linkedOrderId:'foreign'},{trackingId:'1234567890124'},{statusOnly:true}])assert.deepEqual(carrierLabelPackingItems({...original,...patch},[localOrder]),[])
const child={...original,_id:'2',trackingId:'1234567890124',billSource:'carrier_replacement',parentTracking:localOrder.deliveryTracking,associationKind:'redispatch',allocations:[{orderItemId:'i1',quantity:1}]}
assert.deepEqual(carrierLabelPackingItems(child,[localOrder]),['Shirt · ສີດຳ · M × 1'])
for(const patch of [{parentTracking:'1234567890125'},{allocations:[{orderItemId:'i1',quantity:3}]},{allocations:[{orderItemId:'i1',quantity:1},{orderItemId:'i1',quantity:1}]},{allocations:[{orderItemId:'unknown',quantity:1}]},{associationKind:'unknown'}])assert.deepEqual(carrierLabelPackingItems({...child,...patch},[localOrder]),[])
const longName='ສິນຄ້າ '.repeat(35)+'M'
const longHtml=labelDocument([{...label,packingItems:[longName+' × 1','<unsafe>'] }])
assert.match(longHtml,/M × 1/)
assert.match(longHtml,/&lt;unsafe&gt;/)
assert.doesNotMatch(longHtml,/QA shirt × 1/)
assert.match(labelDocument([{...label,contents:longName}]),/M<\/b>/)
console.log('PASS exact variants and per-replacement allocation without silent parcel label truncation')
