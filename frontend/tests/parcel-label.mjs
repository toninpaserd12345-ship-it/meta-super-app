import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import {createRequire} from 'node:module'
import ts from 'typescript'
import {BitArray,Code128Reader} from '@zxing/library'
const require=createRequire(import.meta.url)
const exports={}
new Function('exports','require',ts.transpileModule(readFileSync(new URL('../utils/parcel-label.ts',import.meta.url),'utf8'),{compilerOptions:{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022,esModuleInterop:true}}).outputText)(exports,require)
const {barcodeSvg,labelDocument,uniqueLabels,validCarrierTracking,openParcelLabels}=exports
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
assert.throws(()=>barcodeSvg('ບິນ'))
const label={code:'1234567890123',codeKind:'carrier',carrier:'Anousith Express',recipient:'<script>alert(1)</script>',phone:'00000000',destination:'QA branch',sender:'QA Shop',origin:'QA origin',contents:'QA shirt × 1',cod:'112,000 LAK',reference:'QA order'}
const second={...label,code:'1234567890124',recipient:'Second test'}
assert.equal(uniqueLabels([label,label,second]).length,2)
const html=labelDocument([label,label,second])
assert.equal((html.match(/<article class="label">/g)||[]).length,2)
assert.match(html,/Print \(2\)/)
assert.match(html,/size:100mm 150mm/)
assert.match(html,/page-break-after:always/)
assert.match(html,/&lt;script&gt;/)
assert.doesNotMatch(html,/<script>/)
assert.throws(()=>labelDocument([{...label,code:'NOT-VERIFIED'}]))
assert.match(labelDocument([{...label,codeKind:'order',code:'ORD-QA-1'}]),/Order ID/)
assert.match(labelDocument([label],'a4'),/size:A4/)
let printed=0,output='',height=567
const callbacks={},style={textContent:''},warning={textContent:''}
global.window={open:()=>({document:{open(){},write(v){output=v},close(){},getElementById(id){if(id==='page-size')return style;if(id==='print-warning')return warning;return {addEventListener(event,fn){assert.equal(event,'click');callbacks[id]=fn}}},querySelectorAll(){return [{getBoundingClientRect(){return {height,width:378}}}]}},print(){printed++}})}
assert.equal(openParcelLabels([label,second]),true)
assert.equal(printed,0)
callbacks.print()
assert.equal(printed,1)
assert.match(style.textContent,/100mm 150mm/)
height=610
callbacks.print()
assert.equal(printed,1)
assert.match(warning.textContent,/exceeds paper/)
callbacks['print-a4']()
assert.equal(printed,2)
assert.match(style.textContent,/A4/)
assert.match(output,/Print \(2\)/)
global.window={open:()=>null}
assert.equal(openParcelLabels([label]),false)
console.log('PASS independent ZXing Code128 decode; deduplicated and escaped one-label-per-page batch; paper overflow guard, A4 fallback and popup handling')
