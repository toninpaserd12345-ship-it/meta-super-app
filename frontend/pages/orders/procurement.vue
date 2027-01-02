<script setup lang="ts">
import { procurementRecoveryScope, readProcurementPending, procurementDigest, sameProcurementPending, procurementConfirmed, type ProcurementKind, type ProcurementPending } from "~/utils/procurement-recovery"
import { purchaseReturnLimits } from "~/utils/purchase-return"
import { businessDateKey, formatBusinessDate } from "~/utils/business-time"
import type { ItemsResponse, Product, Warehouse } from '~/types/automation'

definePageMeta({ middleware: 'auth' })
const { can, activeAccount, user } = useAuth()
const { l }=useLocale()
const view=ref<'list'|'create'|'suppliers'>('list')
const tabs=computed(()=>[{value:'list' as const,label:l({lo:'ໃບສັ່ງຊື້',th:'ใบสั่งซื้อ',en:'Purchases'})},{value:'create' as const,label:l({lo:'ສ້າງໃໝ່',th:'สร้างใหม่',en:'New purchase'})},{value:'suppliers' as const,label:l({lo:'ຜູ້ສະໜອງ',th:'ผู้ขาย',en:'Suppliers'})}])
if (!can('settings:update')) throw createError({ statusCode: 403 })
type Supplier = { id: string; name: string; phone: string; note: string; archived: boolean }
type DraftItem = { productId: string; color: string; size: string; quantity: number; unitCost: number }
type Item = DraftItem & { id: string; received: number; returned: number; landedTotal: number }
type Purchase = { id: string; requestKey?: string; supplierId: string; warehouseId: string; status: string; currency: string; total: number; paid: number; supplierCredit: number; purchaseDate: string; dueDate: string; reference: string; document: string; receivedCost: number; items: Item[]; events?: { id: string; requestKey?: string; kind: string; quantity: number; amount: number; credit?: number; reference: string; moneyEventId?: string; paymentMethod?: string; paymentDate?: string; createdAt: string }[] }
const base = '/api/proxy/api/v1/procurement'
const catalog = '/api/proxy/api/v1'
const suppliers = ref<Supplier[]>([])
const purchases = ref<Purchase[]>([])
const payables = ref<{ supplierId: string; currency: string; outstanding: number; nextDueDate: string | null }[]>([])
const products = ref<Product[]>([])
const warehouses = ref<Warehouse[]>([])
const selected = ref<Purchase>()
type PurchaseDocument={id:string;filename:string;contentType:string;size:number}
const documents=ref<PurchaseDocument[]>([]),docFile=ref<File>(),docBusy=ref(false)
async function loadDocs(id:string){
 const workspace=activeAccount.value?.id
 try{const r=await $fetch<ItemsResponse<PurchaseDocument>>(base+'/purchases/'+id+'/documents',{headers:{'X-Packdee-Workspace':workspace||''},retry:0});if(activeAccount.value?.id===workspace&&selected.value?.id===id)documents.value=r.items||[]}catch{documents.value=[]}
}
watch(()=>selected.value?.id,id=>{documents.value=[];docFile.value=undefined;if(id)void loadDocs(id)})
function pickDocument(e:Event){const input=e.target as HTMLInputElement;docFile.value=input.files?.[0];input.value=''}
async function uploadDocument(){
 const p=selected.value, f=docFile.value,workspace=activeAccount.value?.id
 if(!p||!f||!workspace||f.size>2*1024*1024||docBusy.value)return
 docBusy.value=true;error.value=''
 try{const bytes=new Uint8Array(await f.arrayBuffer());let content='';for(let i=0;i<bytes.length;i+=32768)content+=String.fromCharCode(...bytes.subarray(i,i+32768));if(activeAccount.value?.id!==workspace||selected.value?.id!==p.id)return
 await $fetch(base+'/purchases/'+p.id+'/documents',{method:'POST',headers:{'X-Packdee-Workspace':workspace},body:{filename:f.name,contentBase64:btoa(content)},retry:0});docFile.value=undefined;await loadDocs(p.id)
 }catch(e){error.value=message(e)}finally{docBusy.value=false}
}
async function downloadDocument(doc:PurchaseDocument){
 const p=selected.value,workspace=activeAccount.value?.id;if(!p||!workspace||docBusy.value)return
 docBusy.value=true;try{const r=await $fetch<{filename:string;contentType:string;contentBase64:string}>(base+'/purchases/'+p.id+'/documents/'+doc.id,{headers:{'X-Packdee-Workspace':workspace},retry:0});if(activeAccount.value?.id!==workspace)return
 const bytes=Uint8Array.from(atob(r.contentBase64),x=>x.charCodeAt(0));const url=URL.createObjectURL(new Blob([bytes],{type:r.contentType}));const a=document.createElement('a');a.href=url;a.download=r.filename;a.click();setTimeout(()=>URL.revokeObjectURL(url),1000)
 }catch(e){error.value=message(e)}finally{docBusy.value=false}
}

const supplier = ref({ id: '', name: '', phone: '', note: '', archived: false })
const blankItem = (): DraftItem => ({ productId: '', color: '', size: '', quantity: 1, unitCost: 0 })
const blankPurchase=()=>({supplierId:'',warehouseId:'',currency:'LAK',reference:'',document:'',purchaseDate:businessDateKey(),dueDate:'',freight:0,duty:0,discount:0,items:[blankItem()]})
const form=ref(blankPurchase())
const draftSubtotal=computed(()=>form.value.items.reduce((sum,item)=>sum+(Number(item.quantity)||0)*(Number(item.unitCost)||0),0))
const draftTotal=computed(()=>draftSubtotal.value+Number(form.value.freight||0)+Number(form.value.duty||0)-Number(form.value.discount||0))
const draftValid=computed(()=>!!form.value.supplierId&&!!form.value.warehouseId&&/^[A-Za-z]{3}$/.test(form.value.currency)&&form.value.items.every(i=>i.productId&&Number.isInteger(i.quantity)&&i.quantity>0&&i.quantity<=10000&&Number.isInteger(i.unitCost)&&i.unitCost>=0)&&Number.isSafeInteger(draftTotal.value)&&draftTotal.value>=0)
const receiptMaximum=computed(()=>{const item=selected.value?.items.find(i=>i.id===receipt.value.itemId);return item?item.quantity-item.received:0})
const receipt = ref({ itemId: '', quantity: 1, reference: '' })
const supplierReturn = ref({ itemId: '', quantity: 1, amount: 0, reference: '' })
const returnLimits=computed(()=>purchaseReturnLimits(selected.value?.items.find(i=>i.id===supplierReturn.value.itemId),supplierReturn.value.quantity,Math.max(0,(selected.value?.total||0)-(selected.value?.paid||0)-(selected.value?.supplierCredit||0))))
const returnValid=computed(()=>!!supplierReturn.value.itemId&&returnLimits.value.valid&&Number.isSafeInteger(supplierReturn.value.amount)&&supplierReturn.value.amount>=0&&supplierReturn.value.amount<=returnLimits.value.maxCredit&&!!supplierReturn.value.reference.trim()&&supplierReturn.value.reference.trim().length<=250)

const blankPayment = () => ({ amountMinor: 0, reference: '', method: '', date: '', confirmed: false })
const payment = ref(blankPayment())
const outstanding=computed(()=>Math.max(0,(selected.value?.total||0)-(selected.value?.paid||0)-(selected.value?.supplierCredit||0)))
const receiptValid=computed(()=>!!receipt.value.itemId&&Number.isSafeInteger(receipt.value.quantity)&&receipt.value.quantity>=1&&receipt.value.quantity<=receiptMaximum.value&&receipt.value.reference.trim().length<=250)
const paymentValid=computed(()=>can('analytics:read')&&Number.isSafeInteger(payment.value.amountMinor)&&payment.value.amountMinor>0&&payment.value.amountMinor<=outstanding.value&&['cash','transfer'].includes(payment.value.method)&&/^\d{4}-\d{2}-\d{2}$/.test(payment.value.date)&&payment.value.date<=businessDateKey()&&!!payment.value.reference.trim()&&payment.value.reference.trim().length<=120&&payment.value.confirmed)
const busy = ref(false)
const error = ref('')
const notice = ref('')
const pending=ref<ProcurementPending|null>(null)
const recoveryScope=computed(()=>user.value?.id!=null&&activeAccount.value?.id?procurementRecoveryScope(user.value.id,activeAccount.value.id):'')
const recoveryMessage=()=>l({lo:'ມີລາຍການທີ່ຍັງບໍ່ຮູ້ຜົນ. ກວດປະຫວັດກ່ອນ; ຖ້າບໍ່ມີ ໃຫ້ໃສ່ຂໍ້ມູນເດີມແລ້ວລອງບັນທຶກຄືນ.',th:'มีรายการที่ยังไม่ทราบผล ตรวจประวัติก่อน หากไม่พบให้กรอกข้อมูลเดิมแล้วบันทึกซ้ำ',en:'A purchase operation is unconfirmed. Check history first; if absent, re-enter the same details and retry.'})
function refreshPending(){try{pending.value=recoveryScope.value?readProcurementPending(localStorage,recoveryScope.value):null}catch(e){error.value=message(e)}}
function clearPending(scope:string,key:string){if(readProcurementPending(localStorage,scope)?.key===key)localStorage.removeItem(scope);if(scope===recoveryScope.value)refreshPending()}
async function beginPending(kind:ProcurementKind,purchaseId:string,payload:unknown,scope:string){
 const digest=await procurementDigest(kind,purchaseId,payload)
 if(scope!==recoveryScope.value)throw new Error(recoveryMessage())
 const reserve=()=>{
  if(scope!==recoveryScope.value)throw new Error(recoveryMessage())
  const prior=readProcurementPending(localStorage,scope)
  if(prior&&!sameProcurementPending(prior,kind,purchaseId,digest))throw new Error(recoveryMessage())
  const next=prior||{kind,purchaseId,key:crypto.randomUUID(),digest}
  localStorage.setItem(scope,JSON.stringify(next))
  pending.value=next;return next
 }
 return navigator.locks?await navigator.locks.request(scope,reserve):reserve()
}
async function checkPending(){
 const scope=recoveryScope.value, workspace=activeAccount.value?.id
 if(!scope||!workspace)return
 await run(async()=>{
  const p=readProcurementPending(localStorage,scope);if(!p)return
  const headers={'X-Packdee-Workspace':workspace}
  let row:Purchase|undefined
  if(p.kind==='create')row=(await $fetch<ItemsResponse<Purchase>>(base+'/purchases',{headers,retry:0})).items?.find(x=>procurementConfirmed(p,x))
  else row=await $fetch<Purchase>(base+'/purchases/'+encodeURIComponent(p.purchaseId),{headers,retry:0})
  if(scope!==recoveryScope.value)return
  if(row&&procurementConfirmed(p,row)){clearPending(scope,p.key);selected.value=row;view.value='list';notice.value=l({lo:'ກວດພົບລາຍການບັນທຶກແລ້ວ',th:'พบรายการที่บันทึกแล้ว',en:'Saved operation found'});await load()}
  else {if(row){selected.value=row;view.value='list'}else if(p.kind==='create')view.value='create';error.value=recoveryMessage()}
 })
}
function definiteRejection(e:unknown){const x=e as {statusCode?:number;data?:{error?:{code?:string}}};return [400,409].includes(x.statusCode||0)&&['invalid_procurement','invalid_payment_evidence','closed_cash_date','purchase_payment_conflict'].includes(x.data?.error?.code||'')}
let loadVersion = 0
function variants(id: string): { color: string; size: string }[] {
  try {
    const value = JSON.parse(products.value.find(item => item.id === id)?.variants || '[]')
    return Array.isArray(value) ? value : []
  } catch { return [] }
}
function selectSku(item: DraftItem, value: string) {
  const variant = variants(item.productId)[Number(value)]
  item.color = variant?.color || ''
  item.size = variant?.size || ''
}
const minorScale = (currency: string) => ['THB','USD'].includes(currency.toUpperCase()) ? 100 : 1
const money = (amount: number, currency: string) => (amount/minorScale(currency)).toLocaleString('en-US',{minimumFractionDigits:minorScale(currency)===100?2:0,maximumFractionDigits:2}) + ' ' + currency
const productName = (id: string) => products.value.find(item => item.id === id)?.name || id
const supplierName = (id: string) => suppliers.value.find(item => item.id === id)?.name || id
const statuses: Record<string, string> = { ordered: 'ລໍຖ້າຮັບ', partial: 'ຮັບບາງສ່ວນ', received: 'ຮັບຄົບ' }
function message(failure: unknown) {
  const detail = failure as { data?: { error?: { message?: string } }; message?: string }
  return detail.data?.error?.message || detail.message || 'ບັນທຶກບໍ່ສຳເລັດ'
}
async function load() {
  const version = ++loadVersion
  const workspace = activeAccount.value?.id
  try {
    const [s, o, p, w, payableResult] = await Promise.all([
      $fetch<ItemsResponse<Supplier>>(base + '/suppliers'), $fetch<ItemsResponse<Purchase>>(base + '/purchases'),
      $fetch<ItemsResponse<Product>>(catalog + '/products'), $fetch<ItemsResponse<Warehouse>>(catalog + '/warehouses'),
      $fetch<ItemsResponse<(typeof payables.value)[number]>>(base + '/payables'),
    ])
    if (version !== loadVersion || workspace !== activeAccount.value?.id) return
    suppliers.value = s.items || []; purchases.value = o.items || []; products.value = p.items || []; warehouses.value = w.items || []; payables.value = payableResult.items || []; if(!form.value.warehouseId)form.value.warehouseId=warehouses.value.find(x=>x.isActive&&x.isDefault)?.id||warehouses.value.find(x=>x.isActive)?.id||''
  } catch (failure) {
    if (version === loadVersion) error.value = message(failure)
  }
}
async function run(action: () => Promise<void>) {
  if (busy.value || !can('settings:update')) return
  busy.value = true; error.value = ''; notice.value = ''
  try { await action() }
  catch (failure) { error.value = message(failure) }
  finally { busy.value = false }
}
async function open(id: string) {
  const workspace = activeAccount.value?.id
  const result = await $fetch<Purchase>(base + '/purchases/' + encodeURIComponent(id),{headers:{'X-Packdee-Workspace':workspace||''},retry:0})
  if (workspace !== activeAccount.value?.id) return
  if(selected.value?.id!==result.id){receipt.value={itemId:'',quantity:1,reference:''};supplierReturn.value={itemId:'',quantity:1,amount:0,reference:''};payment.value=blankPayment()}
  selected.value = result
  const scope=recoveryScope.value,p=scope?readProcurementPending(localStorage,scope):null
  if(p&&procurementConfirmed(p,result))clearPending(scope,p.key)
}
async function saveSupplier(archive = false) {
  const id = supplier.value.id
  await run(async () => {
    await $fetch(base + '/suppliers' + (id ? '/' + encodeURIComponent(id) : ''), {
      method: archive ? 'DELETE' : id ? 'PUT' : 'POST', body: archive ? undefined : supplier.value,
    })
    supplier.value = { id: '', name: '', phone: '', note: '', archived: false }
    notice.value = 'ບັນທຶກຜູ້ສະໜອງແລ້ວ'
    await load()
  })
}
async function createPurchase() {
  const workspace=activeAccount.value?.id
  const scope=recoveryScope.value
  if(!workspace||!scope||!draftValid.value)return
  await run(async () => {
    const payload=JSON.parse(JSON.stringify(form.value))
    const p=await beginPending('create','',payload,scope)
    let row:Purchase
    try{row=await $fetch<Purchase>(base + '/purchases', { method: 'POST', body: {...payload,requestKey:p.key},headers:{'X-Packdee-Workspace':workspace},retry:0 })}
    catch(e){if(definiteRejection(e))clearPending(scope,p.key);throw e}
    if(!procurementConfirmed(p,row))throw new Error(recoveryMessage())
    clearPending(scope,p.key)
    if(workspace!==activeAccount.value?.id)return
    const supplierId=form.value.supplierId,warehouseId=form.value.warehouseId
    form.value={...blankPurchase(),supplierId,warehouseId}
    selected.value = row
    view.value='list'
    notice.value = 'ສ້າງໃບສັ່ງຊື້ແລ້ວ'
    await load()
  })
}
async function record(kind: 'receipts' | 'payments' | 'returns') {
  const row = selected.value,workspace=activeAccount.value?.id,scope=recoveryScope.value
  if (!row||!workspace||!scope||(kind==='returns'&&!returnValid.value)||(kind==='receipts'&&!receiptValid.value)||(kind==='payments'&&!paymentValid.value)) return
  await run(async () => {
    const payload = { ...(kind === 'receipts' ? receipt.value : kind === 'returns' ? supplierReturn.value : payment.value) }
    const p=await beginPending(kind,row.id,payload,scope)
    let updated:Purchase
    try{updated=await $fetch<Purchase>(base + '/purchases/' + encodeURIComponent(row.id) + '/' + kind, {
      method: 'POST', body: { ...payload, requestKey: p.key }, headers:{'X-Packdee-Workspace':workspace},retry: 0,
    })}catch(e){if(definiteRejection(e))clearPending(scope,p.key);throw e}
    if(!procurementConfirmed(p,updated))throw new Error(recoveryMessage())
    clearPending(scope,p.key)
    if(workspace!==activeAccount.value?.id||selected.value?.id!==row.id)return
    selected.value = updated
    if (kind === 'receipts') receipt.value = { itemId: '', quantity: 1, reference: '' }
    else if (kind === 'returns') supplierReturn.value = { itemId: '', quantity: 1, amount: 0, reference: '' }
    else payment.value = blankPayment()
    notice.value = 'ບັນທຶກແລ້ວ'
    await load()
  })
}
function onPendingStorage(e:StorageEvent){if(e.key===recoveryScope.value)refreshPending()}
onMounted(()=>{refreshPending();window.addEventListener('storage',onPendingStorage);void load()})
onBeforeUnmount(()=>window.removeEventListener('storage',onPendingStorage))
watch(recoveryScope,()=>{if(import.meta.client)refreshPending()})
watch(() => activeAccount.value?.id, () => {
  suppliers.value = []; purchases.value = []; products.value = []; warehouses.value = []; payables.value = []; selected.value = undefined
  supplier.value = { id: '', name: '', phone: '', note: '', archived: false }
  form.value = blankPurchase()
  receipt.value = { itemId: '', quantity: 1, reference: '' }
  payment.value = blankPayment()
  supplierReturn.value = { itemId: '', quantity: 1, amount: 0, reference: '' }
  void load()
})
</script>

<template>
  <div class="procurement">
    <AppPageHeader :title="l({lo:'ຈັດຊື້ & ຜູ້ສະໜອງ',th:'จัดซื้อและผู้ขาย',en:'Purchasing & suppliers'})"><AppBackButton/></AppPageHeader>
    <AppWorkflowTabs v-model="view" :items="tabs" :label="l({lo:'ຈັດຊື້',th:'จัดซื้อ',en:'Purchasing'})" :disabled="busy"/>
    <p v-if="error" role="alert" class="error">{{ error }}</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <section v-if="pending" class="panel" role="status"><p>{{recoveryMessage()}}</p><button type="button" :disabled="busy" @click="checkPending">{{l({lo:'ກວດລາຍການຄ້າງ',th:'ตรวจรายการค้าง',en:'Check pending operation'})}}</button></section>
    <section v-show="view==='suppliers'" class="panel">
      <h2>{{l({lo:'ຜູ້ສະໜອງ',th:'ผู้ขาย',en:'Suppliers'})}}</h2>
      <div class="row" v-for="item in suppliers" :key="item.id">
        <span>{{ item.name }} · {{ item.phone }} {{ item.archived ? '· ປິດໃຊ້' : '' }}</span>
        <button type="button" :disabled="busy" @click="supplier = { ...item }">ແກ້ໄຂ</button>
      </div>
      <form @submit.prevent="saveSupplier()">
        <label>ຊື່<input v-model="supplier.name" required maxlength="120"></label>
        <label>ເບີໂທ<input v-model="supplier.phone" type="tel"></label>
        <label>ໝາຍເຫດ<input v-model="supplier.note"></label>
        <label v-if="supplier.id" class="row"><input v-model="supplier.archived" type="checkbox">ປິດໃຊ້</label>
        <div class="row"><button type="submit" class="primary-action" :disabled="busy">ບັນທຶກ</button><button v-if="supplier.id" type="button" :disabled="busy" @click="supplier = { id: '', name: '', phone: '', note: '', archived: false }">ເພີ່ມໃໝ່</button></div>
      </form>
    </section>

    <section v-show="view==='create'" class="panel">
      <h2>{{l({lo:'ສ້າງໃບສັ່ງຊື້',th:'สร้างใบสั่งซื้อ',en:'New purchase'})}}</h2>
      <form @submit.prevent="createPurchase">
        <label>ຜູ້ສະໜອງ<select v-model="form.supplierId" required><option value="">ເລືອກ</option><option v-for="item in suppliers.filter(s => !s.archived)" :key="item.id" :value="item.id">{{ item.name }}</option></select></label>
        <label>ສາງ<select v-model="form.warehouseId" required><option value="">ເລືອກ</option><option v-for="item in warehouses.filter(w => w.isActive)" :key="item.id" :value="item.id">{{ item.name }}</option></select></label>
        <label>ສະກຸນເງິນ<input v-model="form.currency" maxlength="3" pattern="[A-Za-z]{3}" required></label>
        <div class="grid">
          <label>ວັນທີຊື້<input v-model="form.purchaseDate" type="date"></label>
          <label>ຄົບກຳນົດຈ່າຍ<input v-model="form.dueDate" type="date" :min="form.purchaseDate || undefined"></label>
        </div>
        <label>ເລກອ້າງອີງ<input v-model="form.reference" maxlength="250"></label>
        <label>ລະຫັດ ຫຼື ລາຍລະອຽດເອກະສານ<input v-model="form.document" maxlength="1000"></label>
        <p>ໃສ່ຈຳນວນເງິນຕາມສະກຸນເງິນທີ່ເລືອກ</p>
        <div class="grid">
          <label>ຄ່າຂົນສົ່ງ · {{form.currency}}{{!['LAK','THB','USD'].includes(form.currency.toUpperCase())?' (minor units)':''}}<NumericInput :scale="minorScale(form.currency)" :step="minorScale(form.currency)===100?0.01:1" v-model.number="form.freight"  min="0" required/></label>
          <label>ພາສີ · {{form.currency}}{{!['LAK','THB','USD'].includes(form.currency.toUpperCase())?' (minor units)':''}}<NumericInput :scale="minorScale(form.currency)" :step="minorScale(form.currency)===100?0.01:1" v-model.number="form.duty"  min="0" required/></label>
          <label>ສ່ວນຫຼຸດ · {{form.currency}}{{!['LAK','THB','USD'].includes(form.currency.toUpperCase())?' (minor units)':''}}<NumericInput :scale="minorScale(form.currency)" :step="minorScale(form.currency)===100?0.01:1" v-model.number="form.discount"  min="0" required/></label>
        </div>
        <fieldset v-for="(item, index) in form.items" :key="index">
          <label>ສິນຄ້າ<select v-model="item.productId" required @change="selectSku(item, '0')"><option value="">ເລືອກ</option><option v-for="p in products" :key="p.id" :value="p.id">{{ p.name }}</option></select></label>
          <label v-if="variants(item.productId).length">SKU<select :value="variants(item.productId).findIndex(v => (v.color || '') === item.color && (v.size || '') === item.size)" @change="selectSku(item, ($event.target as HTMLSelectElement).value)"><option v-for="(v, i) in variants(item.productId)" :key="i" :value="i">{{ v.color }} / {{ v.size }}</option></select></label>
          <div class="grid">
            <label>ຈຳນວນ<NumericInput v-model.number="item.quantity"  min="1" max="10000" required/></label>
            <label>ຕົ້ນທຶນຕໍ່ໜ່ວຍ · {{form.currency}}{{!['LAK','THB','USD'].includes(form.currency.toUpperCase())?' (minor units)':''}}<NumericInput :scale="minorScale(form.currency)" :step="minorScale(form.currency)===100?0.01:1" v-model.number="item.unitCost"  min="0" required/></label>
          </div>
          <button v-if="form.items.length > 1" type="button" @click="form.items.splice(index, 1)">ລຶບລາຍການ</button>
        </fieldset>
        <div class="purchase-summary" aria-live="polite"><div><small>{{l({lo:'ລວມສິນຄ້າ',th:'รวมสินค้า',en:'Items subtotal'})}}</small><strong>{{money(draftSubtotal,form.currency)}}</strong></div><div><small>{{l({lo:'ຍອດສັ່ງຊື້ລວມ',th:'ยอดสั่งซื้อรวม',en:'Purchase total'})}}</small><strong>{{money(draftTotal,form.currency)}}</strong></div></div>
        <div class="row"><button type="button" :disabled="busy || form.items.length >= 100" @click="form.items.push(blankItem())">ເພີ່ມລາຍການ</button><button type="submit" class="primary-action" :disabled="busy||!draftValid">ສ້າງໃບສັ່ງຊື້</button></div>
      </form>
    </section>

    <section v-if="selected&&view==='list'" class="panel">
      <h2>{{ supplierName(selected.supplierId) }} · {{ statuses[selected.status] || selected.status }}</h2>
      <p>ຍອດສັ່ງຊື້ {{ money(selected.total, selected.currency) }} · ຕົ້ນທຶນທີ່ຮັບ {{ money(selected.receivedCost, selected.currency) }}</p>
      <p>ຈ່າຍແລ້ວ {{ money(selected.paid, selected.currency) }} · ຄ້າງຈ່າຍ {{ money(selected.total - selected.paid - (selected.supplierCredit || 0), selected.currency) }}</p>
      <p v-if="selected.reference || selected.document">{{ selected.reference }} · {{ selected.document }}</p>
      <p v-if="selected.purchaseDate || selected.dueDate">{{ selected.purchaseDate }} · ຄົບກຳນົດ {{ selected.dueDate }}</p>
      <p v-if="selected.supplierCredit">ຍອດຫັກຈາກຜູ້ສະໜອງ {{ money(selected.supplierCredit, selected.currency) }}</p>
      <ul><li v-for="item in selected.items" :key="item.id">{{ productName(item.productId) }} {{ item.color }} {{ item.size }} · {{ item.received }}/{{ item.quantity }} · ສົ່ງຄືນ {{ item.returned || 0 }} · {{ money(item.landedTotal, selected.currency) }}</li></ul>

      <form v-if="selected.status !== 'received' " @submit.prevent="record('receipts')" class="purchase-action"><h3>{{l({lo:"ຮັບສິນຄ້າ",th:"รับสินค้า",en:"Receive inventory"})}}</h3>
        <label>ລາຍການທີ່ຮັບ<select v-model="receipt.itemId" required><option value="">ເລືອກ</option><option v-for="item in selected.items.filter(i => i.received < i.quantity)" :key="item.id" :value="item.id">{{ productName(item.productId) }} {{ item.color }} {{ item.size }} · {{ item.quantity - item.received }}</option></select></label>
        <label>ຈຳນວນທີ່ຮັບ<NumericInput v-model.number="receipt.quantity" min="1" :max="receiptMaximum" required/></label>
        <label>ເລກອ້າງອີງ<input v-model="receipt.reference"></label>
        <button :disabled="busy||!receiptValid">ບັນທຶກຮັບສິນຄ້າ</button>
      </form>
      <form v-if="can('analytics:read') && selected.total - selected.paid - (selected.supplierCredit || 0) > 0" @submit.prevent="record('payments')" class="purchase-action"><h3>{{l({lo:'ບັນທຶກເງິນຈ່າຍ',th:'บันทึกเงินจ่าย',en:'Record payment'})}}</h3>
        <label>ຈຳນວນທີ່ຈ່າຍແລ້ວ · {{selected.currency}}{{!['LAK','THB','USD'].includes(selected.currency.toUpperCase())?' (minor units)':''}}<NumericInput :scale="minorScale(selected.currency)" :step="minorScale(selected.currency)===100?0.01:1" v-model.number="payment.amountMinor"  min="1" :max="selected.total - selected.paid - (selected.supplierCredit || 0)" required/></label>
        <label>ວິທີຈ່າຍ<select v-model="payment.method" required><option value="">ເລືອກ</option><option value="cash">ເງິນສົດ</option><option value="transfer">ໂອນເງິນ</option></select></label>
        <label>ວັນທີຈ່າຍຈິງ<input v-model="payment.date" type="date" required></label>
        <label>ເລກໃບຮັບເງິນ ຫຼື ເລກໂອນ<input v-model.trim="payment.reference" maxlength="120" required></label>
        <label class="row"><input v-model="payment.confirmed" type="checkbox" required>ຢືນຢັນວ່າຈ່າຍແລ້ວ ແລະ ມີຫຼັກຖານ</label>
        <p>ບັນທຶກການຈ່າຍເທົ່ານັ້ນ</p>
        <button :disabled="busy||!paymentValid">ບັນທຶກການຈ່າຍ</button>
      </form>
      <details v-if="selected.items.some(i => i.received > (i.returned || 0))">
        <summary>ສົ່ງຄືນຜູ້ສະໜອງ</summary>
        <form @submit.prevent="record('returns')">
          <label>ລາຍການ<select v-model="supplierReturn.itemId" required><option value="">ເລືອກ</option><option v-for="item in selected.items.filter(i => i.received > (i.returned || 0))" :key="item.id" :value="item.id">{{ productName(item.productId) }} {{ item.color }} {{ item.size }}</option></select></label>
          <label>ຈຳນວນສົ່ງຄືນ<NumericInput v-model.number="supplierReturn.quantity" min="1" :max="returnLimits.maxQuantity" required/></label>
          <label>ຍອດຫັກຄ້າງຈ່າຍ · {{selected.currency}}{{!['LAK','THB','USD'].includes(selected.currency.toUpperCase())?' (minor units)':''}}<NumericInput :scale="minorScale(selected.currency)" :step="minorScale(selected.currency)===100?0.01:1" v-model.number="supplierReturn.amount" min="0" :max="returnLimits.maxCredit" required/></label>
          <small v-if="supplierReturn.itemId">{{l({lo:'ສົ່ງຄືນໄດ້ສູງສຸດ',th:'คืนได้สูงสุด',en:'Max return'})}} {{returnLimits.maxQuantity}} · {{l({lo:'ຫັກຍອດຄ້າງຈ່າຍໄດ້ສູງສຸດ',th:'เครดิตสูงสุด',en:'Max supplier credit'})}} {{money(returnLimits.maxCredit,selected.currency)}}</small>
          <label>ເລກອ້າງອີງ<input v-model.trim="supplierReturn.reference" maxlength="250" required></label>
          <button :disabled="busy||!returnValid">ບັນທຶກສົ່ງຄືນ</button>
        </form>
      </details>
      <h3>ເອກະສານຈັດຊື້</h3>
          <p class="muted">PDF / PNG / JPG ≤ 2 MB · ເອກະສານສ່ວນຕົວຂອງຮ້ານ, ບໍ່ສ້າງ Public URL.</p>
          <label>File<input type="file" accept="application/pdf,image/png,image/jpeg" @change="pickDocument"></label><span v-if="docFile">{{ docFile.name }}</span>
          <v-btn variant="outlined" :disabled="!docFile||docFile.size>2*1024*1024||docBusy" :loading="docBusy" @click="uploadDocument">ແນບເອກະສານ</v-btn>
          <p v-for="doc in documents" :key="doc.id"><v-btn variant="text" :disabled="docBusy" prepend-icon="mdi-download" @click="downloadDocument(doc)">{{doc.filename}}</v-btn></p>
          <h3>ປະຫວັດ</h3>
      <ul><li v-for="event in selected.events || []" :key="event.id">{{ event.kind === 'receipt' ? 'ຮັບເຂົ້າ ' + event.quantity : event.kind === 'return' ? 'ສົ່ງຄືນ ' + event.quantity : 'ຈ່າຍ' }} · {{ money(event.amount, selected.currency) }} {{ event.reference }} · {{ event.paymentDate || (event.createdAt ? formatBusinessDate(event.createdAt) : '—') }}
        <span v-if="event.kind === 'payment'">{{ event.moneyEventId ? (event.paymentMethod === 'cash' ? '· ເງິນສົດ · ລົງບັນຊີແລ້ວ' : '· ໂອນເງິນ · ລົງບັນຊີແລ້ວ') : '· ລາຍການເກົ່າ ຍັງບໍ່ຢືນຢັນຫຼັກຖານ' }}</span></li></ul>
    </section>

    <section v-show="view==='list'" class="panel">
      <h2>ຍອດຄ້າງຈ່າຍຜູ້ສະໜອງ</h2>
      <p v-if="!payables.some(row => row.outstanding > 0)">ບໍ່ມີຍອດຄ້າງຈ່າຍ</p>
      <p v-for="row in payables.filter(row => row.outstanding > 0)" :key="row.supplierId + row.currency">
        {{ supplierName(row.supplierId) }} · {{ money(row.outstanding, row.currency) }} <span v-if="row.nextDueDate">· {{ row.nextDueDate }}</span>
      </p>
    </section>
    <section v-show="view==='list'" class="panel">
      <h2>ໃບສັ່ງຊື້ລ່າສຸດ</h2>
      <p v-if="!purchases.length">ຍັງບໍ່ມີໃບສັ່ງຊື້</p>
      <button v-for="order in purchases" :key="order.id" type="button" class="purchase" :disabled="busy" @click="run(() => open(order.id))">{{ supplierName(order.supplierId) }} · {{ statuses[order.status] || order.status }} · {{ money(order.total, order.currency) }} ›</button>
    </section>
  </div>
</template>

<style scoped>
.procurement { max-width: 840px; margin: auto; padding: 0; display: grid; gap: 16px; }
.panel { background: white; border: 1px solid #dce4ef; border-radius: 12px; padding: 16px; overflow-wrap: anywhere; }
summary { font-weight: 700; cursor: pointer; min-height: 44px; }
form, fieldset { display: grid; gap: 12px; margin-block: 12px; min-width: 0; }
fieldset { border: 1px solid #dce4ef; border-radius: 8px; padding: 12px; }
.grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 145px), 1fr)); gap: 8px; }
.row { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; }
label { display: grid; gap: 4px; min-width: 0; }
input:not([type=checkbox]), select { width: 100%; min-height: 48px; border: 1px solid #ccd7e4; border-radius: 8px; padding: 8px; font-size: 16px; background: #fff; }
button { min-height: 44px; border: 1px solid #ccd7e4; border-radius: 8px; padding: 8px 12px; color: #245a9d; }
button:disabled { opacity: .6; }
.purchase { width: 100%; text-align: start; margin-top: 8px; }
.error { color: #a52a38; }
ul { padding-inline-start: 22px; }
.purchase-summary{display:grid;grid-template-columns:1fr 1fr;gap:12px;padding:14px;background:rgba(var(--v-theme-primary),.05);border:1px solid var(--color-border-subtle);border-radius:12px}.purchase-summary>div{display:grid;gap:4px;min-width:0}.purchase-summary strong{font-size:clamp(15px,3.8vw,20px);font-variant-numeric:tabular-nums}.purchase-action{border-top:1px solid var(--color-border-subtle);padding-top:12px}.purchase-action h3{font-size:15px;margin:0}.procurement :deep(.packdee-page-header){margin-bottom:0}.panel h2{font-size:17px;margin:0 0 8px}.primary-action{background:var(--color-primary);color:white;border-color:var(--color-primary);font-weight:600}
</style>
