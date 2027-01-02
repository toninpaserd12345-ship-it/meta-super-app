<script setup lang="ts">
import type { ItemsResponse, Product, ProductVariant, Warehouse, Order } from '~/types/automation'
import {posMoneyMinor,posAmounts,posPaymentReady} from '~/utils/pos-payment'
import {posRecoveryKey,restorePOS,clearRejectedPOS,checkoutErrorCode,type PendingPOS} from '~/utils/pos-recovery'
definePageMeta({middleware:'auth'})
const {can,activeAccount,user}=useAuth()
const {l}=useLocale()
if(!can('orders:create'))throw createError({statusCode:403,statusMessage:'POS permission required'})
const [{data:productData,pending:productsLoading,error:productsError,refresh:refreshProducts},{data:warehouseData,error:warehouseError,refresh:refreshWarehouses}]=await Promise.all([
  useApi<ItemsResponse<Product>>('/proxy/api/v1/products'),
  useApi<ItemsResponse<Warehouse>>('/proxy/api/v1/warehouses')
])
const warehouses=computed(()=> (warehouseData.value?.items||[]).filter(w=>w.isActive))
const products=computed(()=> (productData.value?.items||[]).filter(p=>p.status==='active'))
const warehouse=ref(warehouses.value.find(w=>w.isDefault)?.id||warehouses.value[0]?.id||'')
const search=ref('')
const category=ref('')
const availabilityFilter=ref<'ready'|'all'>('ready')
const categories=computed(()=>[...new Set(products.value.map(p=>p.category).filter((x):x is string=>!!x))].sort())
function productVariants(p:Product):ProductVariant[]{
  try{const rows=JSON.parse(p.variants||'[]');if(Array.isArray(rows)&&rows.length)return rows.filter(v=>v&&!v.disabled&&typeof v==='object'&&typeof v.color==='string'&&typeof v.size==='string')}catch{return []}
  const colors=p.colors?.split(',').map(v=>v.trim()).filter(Boolean)||[]
  const sizes=p.sizes?.split(',').map(v=>v.trim()).filter(Boolean)||[]
  return (colors.length?colors:['']).flatMap(color=>(sizes.length?sizes:['']).map(size=>({color,size,quantity:p.quantity??0,price:p.salePrice??0})))
}
const matchingProducts=computed(()=>products.value.filter(p=>(!category.value||p.category===category.value)&&[p.name,p.code,p.barcode,...productVariants(p).map(v=>v.sku)].some(v=>v?.toLowerCase().includes(search.value.trim().toLowerCase()))))
const readyCount=computed(()=>matchingProducts.value.filter(readyToSell).length)
const results=computed(()=>matchingProducts.value.filter(p=>search.value.trim()||availabilityFilter.value==='all'||!stockChecked.value||failed.value||readyToSell(p)).sort((a,b)=>Number(readyToSell(b))-Number(readyToSell(a))))
type Line={productId:string;color:string;size:string;quantity:number;unitPrice:number;key:string}
const lines=ref<Line[]>([])
const stock=useCartStock()
const {balances,configured,loading,failed}=stock
const stockChecked=ref(false)
let stockEpoch=0
const selection=ref<Product>()
const choices=computed(()=>selection.value?productVariants(selection.value):[])
const currency=computed(()=>products.value.find(p=>p.id===lines.value[0]?.productId)?.currency||'LAK')
const round=(n:number)=>Math.round((n+Number.EPSILON)*100)/100
const subtotal=computed(()=>round(lines.value.reduce((a,i)=>a+i.quantity*i.unitPrice,0)))
const count=computed(()=>lines.value.reduce((a,i)=>a+(Number(i.quantity)||0),0))
const discount=ref<number|string>(0)
const payment=ref<'cash'|'transfer'>('cash')
const received=ref<number|string|null>(null)
const transferReference=ref('')
const total=computed(()=>round(subtotal.value-Number(discount.value||0)))
const amounts=computed(()=>posAmounts(lines.value,discount.value,currency.value))
const moneyStep=computed(()=>currency.value==='LAK'?1:0.01)
const paymentReview=ref(false)
const saleFingerprint=computed(()=>JSON.stringify([warehouse.value,currency.value,lines.value.map(i=>[i.productId,i.color,i.size,i.quantity,i.unitPrice]),discount.value,payment.value]))
watch(saleFingerprint,()=>{
 if(busy.value||pendingRequest.value)return
 if((received.value!==null&&received.value!=='')||transferReference.value.trim())paymentReview.value=true
 received.value=null;transferReference.value=''
},{flush:'sync'})
watch([received,transferReference],()=>{if((received.value!==null&&received.value!=='')||transferReference.value.trim())paymentReview.value=false})

const customer=ref('');const phone=ref('');const error=ref('');const busy=ref(false);const complete=ref<Order>()
const pendingRequest=shallowRef<PendingPOS>()
const scope=computed(()=>({workspace:activeAccount.value?.id||'',actor:user.value?.id==null?'':String(user.value.id)}))
const recoveryReady=ref(false)
const recoveryError=ref(false)
function restorePending(){
 recoveryReady.value=false;recoveryError.value=false;pendingRequest.value=undefined
 const {workspace,actor}=scope.value
 if(!workspace||!actor||!import.meta.client)return
 try{pendingRequest.value=restorePOS(sessionStorage.getItem(posRecoveryKey(workspace,actor)),workspace,actor)??undefined;recoveryReady.value=true}
 catch{recoveryError.value=true}
}
function persistPending(p:PendingPOS){
 try{sessionStorage.setItem(posRecoveryKey(p.workspace,p.actor),JSON.stringify(p));pendingRequest.value=p;return true}catch{return false}
}
function clearPending(p:PendingPOS){
 try{sessionStorage.removeItem(posRecoveryKey(p.workspace,p.actor))}catch{}
 if(scope.value.workspace===p.workspace&&scope.value.actor===p.actor)pendingRequest.value=undefined
}
const pendingSummary=computed(()=>{
 const b=pendingRequest.value?.body
 if(!b)return ''
 const items=b.items as Line[]
 return items.reduce((n,i)=>n+i.quantity,0)+' · '+money(round(items.reduce((n,i)=>n+i.quantity*i.unitPrice,0)-Number(b.discount||0)),String(b.currency||'LAK'))
})
const screen=ref<'catalog'|'cart'>('catalog')
const brokenImages=ref<string[]>([])
const money=(n:number,c=currency.value)=>new Intl.NumberFormat(undefined,{maximumFractionDigits:2}).format(n)+' '+c
const locked=computed(()=>busy.value||!recoveryReady.value||!!pendingRequest.value)
async function loadStock(){
 const epoch=++stockEpoch,location=warehouse.value,workspace=activeAccount.value?.id
 stockChecked.value=false
 await stock.refreshLocation(location)
 if(epoch===stockEpoch&&location===warehouse.value&&workspace===activeAccount.value?.id&&location&&!failed.value)stockChecked.value=true
}
function retryCatalog(){return Promise.all([refreshProducts(),refreshWarehouses(),loadStock()])}
watch(warehouse,()=>{if(import.meta.client)void loadStock()})
watch(()=>[scope.value.workspace,scope.value.actor],()=>{lines.value=[];selection.value=undefined;complete.value=undefined;warehouse.value='';transferReference.value='';error.value='';customer.value='';phone.value='';received.value=null;discount.value=0;screen.value='catalog';restorePending()},{flush:'sync'})
watch(warehouses,w=>{if(!w.some(x=>x.id===warehouse.value))warehouse.value=w.find(x=>x.isDefault)?.id||w[0]?.id||''})
onMounted(()=>{restorePending();void loadStock()})
function variantAvailable(p:Product,v:ProductVariant){
 return stock.available({productId:p.id,color:v.color,size:v.size})??0
}
function posVariantOverview(p:Product){
 return productVariants(p).filter(v=>!![v.color,v.size].find(x=>x&&x!=='-')).map(v=>({color:v.color,size:v.size,quantity:stock.available({productId:p.id,color:v.color,size:v.size})??null}))
}
function validPrice(p:Product,v:ProductVariant){
 const price=Number(v.price??p.salePrice)
 return price>0&&posMoneyMinor(price,p.currency||'LAK')!==null
}
function readyToSell(p:Product){
 return stockChecked.value&&!loading.value&&!failed.value&&!!warehouse.value&&productVariants(p).some(v=>variantAvailable(p,v)>0&&validPrice(p,v))
}
function visibleSalePrice(p:Product){
 const variants=productVariants(p)
 const availablePrices=variants.filter(v=>validPrice(p,v)&&variantAvailable(p,v)>0).map(v=>Number(v.price??p.salePrice))
 const allPrices=variants.filter(v=>validPrice(p,v)).map(v=>Number(v.price??p.salePrice))
 const values=availablePrices.length?availablePrices:allPrices
 if(!values.length)return '—'
 const min=Math.min(...values),max=Math.max(...values)
 return (min!==max?l({lo:'ຈາກ ',th:'เริ่ม ',en:'From '}):'')+money(min,p.currency||'LAK')
}
const stockNotCounted=computed(()=>warehouse.value&&stockChecked.value&&!loading.value&&!failed.value&&!productsLoading.value&&!productsError.value?products.value.filter(p=>!configured.value.includes(p.id)).length:0)
const product=(id:string)=>products.value.find(p=>p.id===id)
function limit(i:Line){
 const p=product(i.productId);if(!p)return 0
 const v=productVariants(p).find(v=>stock.skuKey(v.color,v.size)===stock.skuKey(i.color,i.size))
 return v?variantAvailable(p,v):0
}
function add(p:Product,v:ProductVariant){
 if(locked.value||!stockChecked.value||loading.value||failed.value)return
 if(lines.value.length&&currency.value!==(p.currency||'LAK')){error.value=l({lo:'1 ບິນ ໃຊ້ໄດ້ສະກຸນເງິນດຽວ',th:'หนึ่งบิลใช้สกุลเงินเดียว',en:'Use one currency per receipt'});return}
 const price=Number(v.price??p.salePrice);if(!validPrice(p,v)){error.value=l({lo:'ຕັ້ງລາຄາຂາຍກ່ອນ',th:'ตั้งราคาขายก่อน',en:'Set sale price first'});return}
 const color=v.color==='-'?'':v.color;const size=v.size==='-'?'':v.size
 const existing=lines.value.find(i=>i.productId===p.id&&i.color===color&&i.size===size)
 const next=existing?lines.value.map(i=>i.key===existing.key?{...i,quantity:i.quantity+1}:i):[...lines.value,{productId:p.id,color,size,quantity:1,unitPrice:price,key:crypto.randomUUID()}]
 if(next.length>30||!stock.check(next)||next.some(i=>i.quantity>limit(i))){error.value=l({lo:'Stock ຂອງ SKU ນີ້ບໍ່ພໍ',th:'สต็อก SKU นี้ไม่พอ',en:'Insufficient SKU stock'});return}
 lines.value=next;selection.value=undefined;error.value=''
}
function select(p:Product){error.value='';if(!readyToSell(p)){error.value=status(p);return}selection.value=p;if(choices.value.length===1)add(p,choices.value[0]!)}
function scan(){
 const query=search.value.trim().toLowerCase();if(!query)return
 const exact=products.value.find(p=>p.code?.toLowerCase()===query||p.barcode?.toLowerCase()===query||p.name.toLowerCase()===query||productVariants(p).some(v=>v.sku?.toLowerCase()===query))
 if(!exact){error.value=l({lo:'ບໍ່ພົບ Barcode / SKU ນີ້',th:'ไม่พบบาร์โค้ด / SKU นี้',en:'Barcode / SKU not found'});return}
 if(!readyToSell(exact)){error.value=status(exact);return}
 const sku=productVariants(exact).find(v=>v.sku?.toLowerCase()===query)
 if(sku)add(exact,sku);else select(exact)
 search.value=''
}
const currentPricesValid=computed(()=>lines.value.every(i=>{
 const p=product(i.productId)
 const v=p&&productVariants(p).find(v=>stock.skuKey(v.color,v.size)===stock.skuKey(i.color,i.size))
 return !!p&&!!v&&(p.currency||'LAK')===currency.value&&Number(v.price??p.salePrice)===i.unitPrice
}))
const cartValid=computed(()=>!!warehouse.value&&stockChecked.value&&!loading.value&&!failed.value&&!productsLoading.value&&!productsError.value&&!warehouseError.value&&!!amounts.value&&stock.check(lines.value)&&currentPricesValid.value&&lines.value.every(i=>i.quantity<=limit(i)))
const valid=computed(()=>cartValid.value&&posPaymentReady(amounts.value,currency.value,payment.value,received.value,transferReference.value))
const change=computed(()=>round(Math.max(0,Number(received.value||0)-total.value)))
const invalidTender=computed(()=>payment.value==='cash'&&received.value!==null&&received.value!==''&&posMoneyMinor(received.value,currency.value)===null)

function increase(i:Line){if(stock.check(lines.value.map(x=>x.key===i.key?{...x,quantity:x.quantity+1}:x))&&i.quantity<limit(i))i.quantity++}
function status(p:Product){
 if(loading.value||(!stockChecked.value&&!failed.value))return l({lo:'ກຳລັງກວດ...',th:'กำลังตรวจ...',en:'Checking…'})
 if(failed.value)return l({lo:'ກວດ Stock ບໍ່ໄດ້',th:'ตรวจสต็อกไม่ได้',en:'Stock unavailable'})
 if(!configured.value.includes(p.id))return l({lo:'ຍັງບໍ່ໄດ້ນັບ Stock',th:'ยังไม่ได้นับสต็อก',en:'Stock not counted'})
 if((balances.value[p.id]||0)<=0)return l({lo:'ສິນຄ້າໝົດ',th:'สินค้าหมด',en:'Out of stock'})
 const variants=productVariants(p)
 if(!variants.some(v=>variantAvailable(p,v)>0))return l({lo:'ຍັງບໍ່ມີ Stock ລາຍ SKU',th:'ยังไม่มีสต็อกแยก SKU',en:'SKU stock unavailable'})
 if(!readyToSell(p))return l({lo:'ກວດລາຄາຂາຍ',th:'ตรวจราคาขาย',en:'Check sale price'})
 return l({lo:'ມີ '+balances.value[p.id]+' ອັນ',th:'มี '+balances.value[p.id]+' ชิ้น',en:balances.value[p.id]+' available'})
}
async function checkout(){
 if(busy.value||!recoveryReady.value||(!valid.value&&!pendingRequest.value))return
 const {workspace,actor}=scope.value
 if(!workspace||!actor||!can('orders:create'))return
 const sameScope=()=>scope.value.workspace===workspace&&scope.value.actor===actor
 const wasPending=!!pendingRequest.value
 busy.value=true;error.value=''
 let request=pendingRequest.value
 try{
  if(!request){
    await loadStock()
    if(!sameScope()||!valid.value)throw new Error(l({lo:'Stock ປ່ຽນແປງ. ກວດບິນຄືນ.',th:'สต็อกเปลี่ยน กรุณาตรวจบิล',en:'Stock changed. Review the cart.'}))
    request={workspace,actor,body:{pos:true,requestKey:crypto.randomUUID(),confirmed:true,warehouseId:warehouse.value,customerName:customer.value.trim()||'Walk-in',customerPhone:phone.value.trim(),currency:currency.value,discount:Number(discount.value||0),shippingFee:0,paymentMethod:payment.value,paymentStatus:'paid',fulfillmentStatus:'delivered',deliveryCourier:'Store Pickup',...(payment.value==='cash'?{cashReceived:Number(received.value)}:{paymentReference:transferReference.value.trim()}),items:lines.value.map(({key,...i})=>i)}}
    if(!persistPending(request)){error.value=l({lo:'ເກັບລະຫັດບິນບໍ່ໄດ້. ຍັງບໍ່ອອກບິນ.',th:'ไม่สามารถเก็บรหัสบิล ยังไม่ได้ออกบิล',en:'Unable to save receipt retry key. No sale submitted.'});return}
  }
  if(request.workspace!==workspace||request.actor!==actor||!sameScope())return
  const order=await $fetch<Order>('/api/proxy/api/v1/orders',{method:'POST',retry:0,headers:{'X-Packdee-Workspace':workspace},body:request.body})
  if(!order?.id||!order?.orderNumber)throw new Error('Receipt response incomplete')
  clearPending(request)
  if(!sameScope())return
  complete.value=order;lines.value=[];discount.value=0;paymentReview.value=false;received.value=null;transferReference.value='';customer.value='';phone.value='';screen.value='catalog'
  try{clearApiCache('/proxy/api/v1/products');await Promise.all([refreshProducts(),loadStock()])}catch{if(sameScope())stockChecked.value=false}
 }catch(e:any){
   if(!sameScope())return
   const http=e?.statusCode||e?.response?.status
   if(request&&clearRejectedPOS(http,wasPending,checkoutErrorCode(e)))clearPending(request)
   error.value=pendingRequest.value?l({lo:'ຍັງບໍ່ຢືນຢັນຜົນ. ກົດລອງບິນເດີມ ຢ່າຮັບເງິນຊ້ຳ.',th:'ยังไม่ยืนยันผล กดลองบิลเดิม อย่ารับเงินซ้ำ',en:'Result unconfirmed. Retry the same receipt; do not collect payment again.'}):e?.data?.message||e?.statusMessage||e?.message||'Checkout failed'
 }finally{busy.value=false}
}
</script>
<template>
 <div class="pos-page" :class="'show-'+screen">
  <header class="pos-header">
   <div><h1>{{l({lo:'ຂາຍໜ້າຮ້ານ',th:'ขายหน้าร้าน',en:'Point of sale'})}}</h1><p>{{l({lo:'ເລືອກສິນຄ້າ ແລະ ອອກບິນ',th:'เลือกสินค้าและออกบิล',en:'Select products and issue a receipt'})}}</p></div>
   <NuxtLink class="history" :to="{path:'/orders',query:{view:'bills',origin:'pos'}}"><v-icon icon="mdi-receipt-text-outline" size="20"/>{{l({lo:'ປະຫວັດບິນ',th:'ประวัติบิล',en:'Receipts'})}}</NuxtLink>
  </header>
  <div v-if="recoveryError" class="notice" role="alert">{{l({lo:'ອ່ານບິນຄ້າງບໍ່ໄດ້. ກວດປະຫວັດບິນກ່ອນ.',th:'อ่านบิลค้างไม่ได้ ตรวจประวัติบิลก่อน',en:'Unable to read pending receipt. Check receipt history before selling.'})}} <button @click="restorePending">{{l({lo:'ໂຫຼດຄືນ',th:'โหลดใหม่',en:'Reload'})}}</button></div>
  <div v-if="pendingRequest" class="notice" role="alert"><strong>{{l({lo:'ມີບິນທີ່ຍັງບໍ່ຢືນຢັນ',th:'มีบิลที่ยังไม่ยืนยัน',en:'Unconfirmed receipt'})}}</strong> · {{pendingSummary}}<p>{{error||l({lo:'ລອງບິນເດີມກ່ອນຂາຍໃໝ່. ຢ່າຮັບເງິນຊ້ຳ.',th:'ลองบิลเดิมก่อนขายใหม่ อย่ารับเงินซ้ำ',en:'Resolve the same receipt before a new sale. Do not collect payment again.'})}}</p><button :disabled="busy" @click="checkout">{{busy?l({lo:'ກຳລັງກວດ...',th:'กำลังตรวจ...',en:'Checking…'}):l({lo:'ກວດບິນເດີມອີກຄັ້ງ',th:'ลองบิลเดิมอีกครั้ง',en:'Retry same receipt'})}}</button></div>
  <div class="location"><v-icon icon="mdi-warehouse" size="20"/><label for="pos-warehouse">{{l({lo:'ສາງ / ສາຂາ',th:'คลัง / สาขา',en:'Stock location'})}}</label><select id="pos-warehouse" v-model="warehouse" :disabled="locked||lines.length>0"><option value="">—</option><option v-for="w in warehouses" :key="w.id" :value="w.id">{{w.name}}</option></select></div>
  <div v-if="warehouseError||!warehouse" class="notice" role="status">{{l({lo:'ເລືອກສາງທີ່ໃຊ້ຂາຍກ່ອນ',th:'เลือกคลังที่ใช้ขายก่อน',en:'Select an active stock location first'})}} <NuxtLink to="/warehouses">{{l({lo:'ຈັດການສາງ',th:'จัดการคลัง',en:'Manage locations'})}}</NuxtLink></div>
  <div v-if="complete" class="success" role="status"><v-icon icon="mdi-check-circle-outline" size="22"/><div><strong>{{lines.length?l({lo:'ບິນຫຼ້າສຸດ',th:'บิลล่าสุด',en:'Last receipt'}):l({lo:'ອອກບິນສຳເລັດ',th:'ออกบิลสำเร็จ',en:'Sale complete'})}}</strong><small>{{complete.orderNumber}} · {{money(complete.totalAmount,complete.currency)}}</small></div><NuxtLink :to="{path:'/orders',query:{view:'bills',origin:'pos',order:complete.id}}">{{l({lo:'ເບິ່ງບິນ',th:'ดูบิล',en:'Receipt'})}} <v-icon icon="mdi-chevron-right" size="18"/></NuxtLink></div>
  <div class="mobile-switch" role="group" :aria-label="l({lo:'ຂາຍ',th:'ขาย',en:'Sale'})">
   <button :aria-pressed="screen==='catalog'" @click="screen='catalog'"><v-icon icon="mdi-package-variant" size="20"/>{{l({lo:'ສິນຄ້າ',th:'สินค้า',en:'Catalog'})}}</button>
   <button :aria-pressed="screen==='cart'" @click="screen='cart'"><v-icon icon="mdi-cart-outline" size="20"/>{{l({lo:'ບິນ',th:'ตะกร้า',en:'Cart'})}} <span v-if="count">{{count}}</span></button>
  </div>
  <div class="pos-grid">
   <section class="catalog">
    <form class="search" @submit.prevent="scan"><v-icon icon="mdi-magnify" size="22"/><input v-model="search" :aria-label="l({lo:'ຄົ້ນຫາສິນຄ້າ SKU Barcode',th:'ค้นหาสินค้า SKU บาร์โค้ด',en:'Search item, SKU or barcode'})" :placeholder="l({lo:'ຊື່ສິນຄ້າ, SKU, Barcode',th:'ชื่อสินค้า SKU หรือบาร์โค้ด',en:'Item name, SKU or barcode'})" type="search" :disabled="locked"/><button type="submit" :disabled="locked||!search.trim()" :aria-label="l({lo:'ເພີ່ມຈາກ Barcode',th:'เพิ่มจากบาร์โค้ด',en:'Add by barcode'})"><v-icon icon="mdi-barcode-scan" size="22"/></button></form>
    <div v-if="categories.length" class="categories" role="group" :aria-label="l({lo:'ໝວດສິນຄ້າ',th:'หมวดสินค้า',en:'Categories'})"><button :aria-pressed="!category" @click="category=''">{{l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'})}}</button><button v-for="c in categories" :key="c" :aria-pressed="category===c" @click="category=c">{{c}}</button></div>
    <div class="sale-availability" role="group" :aria-label="l({lo:'ສະຖານະສິນຄ້າ',th:'สถานะสินค้า',en:'Availability'})"><button type="button" :aria-pressed="availabilityFilter==='ready'" @click="availabilityFilter='ready'">{{l({lo:'ພ້ອມຂາຍ',th:'พร้อมขาย',en:'Ready to sell'})}} <span v-if="stockChecked&&!failed">({{readyCount}})</span></button><button type="button" :aria-pressed="availabilityFilter==='all'" @click="availabilityFilter='all'">{{l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'})}}</button><small v-if="search.trim()">{{l({lo:'ສະແດງທຸກຜົນຄົ້ນຫາ',th:'แสดงผลค้นหาทั้งหมด',en:'All search matches'})}}</small></div>
    <div v-if="stockNotCounted&&!readyCount" class="stock-readiness" role="status"><span><strong>{{stockNotCounted}}</strong> {{l({lo:'ສິນຄ້າຍັງບໍ່ນັບ Stock',th:'สินค้ายังไม่ได้นับสต็อก',en:'products not stock-counted'})}}</span><NuxtLink v-if="can('pages:connect')" :to="{path:'/products',query:{stock:'uncounted',stockLocation:warehouse}}">{{l({lo:'ຈັດການ Stock',th:'จัดการสต็อก',en:'Manage stock'})}} <v-icon icon="mdi-chevron-right" size="16"/></NuxtLink><small v-else>{{l({lo:'ໃຫ້ຜູ້ຈັດການກວດ Stock',th:'ให้ผู้จัดการตรวจสต็อก',en:'Ask a manager to count stock'})}}</small></div>
    <div v-if="productsError||failed" class="notice" role="alert">{{l({lo:'ໂຫຼດສິນຄ້າ ຫຼື Stock ບໍ່ໄດ້',th:'โหลดสินค้า/สต็อกไม่ได้',en:'Could not load products or stock'})}} <button @click="retryCatalog">{{l({lo:'ລອງໃໝ່',th:'ลองใหม่',en:'Retry'})}}</button></div>
    <div v-if="selection" class="sku-select"><div class="sku-title"><strong>{{selection.name}}</strong><button @click="selection=undefined" aria-label="Close SKU selection"><v-icon icon="mdi-close" size="20"/></button></div><p>{{l({lo:'ເລືອກສີ / ຂະໜາດ',th:'เลือกสี / ขนาด',en:'Choose color / size'})}}</p><button v-for="v in choices" :key="stock.skuKey(v.color,v.size)" class="sku-option" :disabled="locked||loading||failed||variantAvailable(selection,v)<=0||!validPrice(selection,v)" @click="add(selection,v)"><div><strong>{{[v.color,v.size].filter(x=>x&&x!=='-').join(' · ')||'Standard'}}</strong><small>{{v.sku||'SKU'}} · {{variantAvailable(selection,v)}} {{l({lo:'ອັນ',th:'ชิ้น',en:'available'})}}</small></div><strong>{{money(Number(v.price??selection.salePrice??0),selection.currency||'LAK')}}</strong><v-icon icon="mdi-plus-circle-outline" size="22"/></button></div>
    <div v-if="productsLoading" class="product-grid"><div v-for="n in 4" :key="n" class="placeholder"/></div>
    <div v-else class="product-grid">
     <button v-for="p in results" :key="p.id" class="product" :class="{unavailable:!loading&&!readyToSell(p)}" type="button" :disabled="locked||!readyToSell(p)" @click="select(p)">
      <div class="product-media"><v-icon icon="mdi-package-variant-closed" size="32" aria-hidden="true"/><img v-if="p.imageUrl&&!brokenImages.includes(p.id)" :src="p.imageUrl" alt="" loading="lazy" @error="brokenImages.push(p.id)"/></div>
      <div class="product-copy"><strong>{{p.name}}</strong><small v-if="p.code||p.barcode">{{p.code||p.barcode}}</small><span class="availability" :class="{ok:readyToSell(p)}">{{status(p)}}</span><b>{{visibleSalePrice(p)}}</b><AppVariantOverview :items="posVariantOverview(p)" :label="l({lo:'ພ້ອມຂາຍຕາມສີ / ເບີ',th:'พร้อมขายตามสี / ไซซ์',en:'Available by color / size'})"/></div>
      <v-icon class="add-icon" icon="mdi-plus" size="20"/>
     </button>
    </div>
    <div v-if="!productsLoading&&!results.length" class="empty"><v-icon icon="mdi-package-variant" size="32"/><p>{{!search.trim()&&matchingProducts.length&&availabilityFilter==='ready'?l({lo:'ບໍ່ມີສິນຄ້າພ້ອມຂາຍໃນສາງນີ້',th:'ไม่มีสินค้าพร้อมขายในคลังนี้',en:'No sellable stock in this location'}):l({lo:'ບໍ່ພົບສິນຄ້າ',th:'ไม่พบสินค้า',en:'No products found'})}}</p><button v-if="matchingProducts.length&&availabilityFilter==='ready'&&!search.trim()" @click="availabilityFilter='all'">{{l({lo:'ເບິ່ງທຸກສິນຄ້າ',th:'ดูสินค้าทั้งหมด',en:'View all products'})}}</button><button v-if="search||category" @click="search='';category=''">{{l({lo:'ລ້າງການຄົ້ນຫາ',th:'ล้างการค้นหา',en:'Clear search'})}}</button><NuxtLink v-else-if="can('pages:read')&&can('pages:connect')" to="/products">{{l({lo:'ເພີ່ມສິນຄ້າ',th:'เพิ่มสินค้า',en:'Add product'})}}</NuxtLink><p v-else>{{l({lo:'ແຈ້ງຜູ້ຈັດການໃຫ້ກວດ Stock',th:'แจ้งผู้จัดการให้ตรวจสต็อก',en:'Ask a manager to check stock'})}}</p></div>
    <div v-if="stockNotCounted&&readyCount" class="stock-readiness" role="status"><span><strong>{{stockNotCounted}}</strong> {{l({lo:'ສິນຄ້າຍັງບໍ່ນັບ Stock',th:'สินค้ายังไม่ได้นับสต็อก',en:'products not stock-counted'})}}</span><NuxtLink v-if="can('pages:connect')" :to="{path:'/products',query:{stock:'uncounted',stockLocation:warehouse}}">{{l({lo:'ຈັດການ Stock',th:'จัดการสต็อก',en:'Manage stock'})}} <v-icon icon="mdi-chevron-right" size="16"/></NuxtLink><small v-else>{{l({lo:'ໃຫ້ຜູ້ຈັດການກວດ Stock',th:'ให้ผู้จัดการตรวจสต็อก',en:'Ask a manager to count stock'})}}</small></div>
    <NuxtLink v-if="can('pages:connect')" class="stock-link" to="/products"><v-icon icon="mdi-package-variant-closed" size="18"/>{{l({lo:'ຈັດການສິນຄ້າ / Stock',th:'จัดการสินค้า / สต็อก',en:'Manage products / stock'})}} <v-icon icon="mdi-chevron-right" size="18"/></NuxtLink>
   </section>
   <section class="cart">
    <header class="cart-head"><div><h2>{{l({lo:'ລາຍການຂາຍ',th:'รายการขาย',en:'Current sale'})}}</h2><small>{{count}} {{l({lo:'ອັນ',th:'ชิ้น',en:'items'})}}</small></div><button class="add-more" type="button" @click="screen='catalog'"><v-icon icon="mdi-plus" size="20"/>{{l({lo:'ເພີ່ມ',th:'เพิ่ม',en:'Add'})}}</button></header>
    <div v-if="!lines.length" class="empty"><v-icon icon="mdi-cart-outline" size="36"/><strong>{{l({lo:'ຍັງບໍ່ມີສິນຄ້າ',th:'ยังไม่มีสินค้า',en:'Your cart is empty'})}}</strong><small>{{l({lo:'ເລືອກສິນຄ້າ ຫຼື Scan Barcode',th:'เลือกสินค้าหรือสแกนบาร์โค้ด',en:'Choose a product or scan its barcode'})}}</small></div>
    <article v-for="i in lines" :key="i.key" class="line">
     <div class="line-info"><strong>{{product(i.productId)?.name}}</strong><small>{{[i.color,i.size].filter(Boolean).join(' · ')}} · {{money(i.unitPrice)}}</small><small :class="{bad:!loading&&i.quantity>limit(i)}">{{l({lo:'ຄົງເຫຼືອ',th:'คงเหลือ',en:'Available'})}} {{loading?'…':limit(i)}}</small></div>
     <strong>{{money(i.quantity*i.unitPrice)}}</strong><div class="step"><button :disabled="locked||i.quantity<=1" @click="i.quantity--" aria-label="Decrease quantity"><v-icon icon="mdi-minus" size="18"/></button><NumericInput v-model.number="i.quantity" min="1" :max="limit(i)" :disabled="locked" aria-label="Quantity"/><button :disabled="locked||i.quantity>=limit(i)||!stock.check(lines.map(x=>x.key===i.key?{...x,quantity:x.quantity+1}:x))" @click="increase(i)" aria-label="Increase quantity"><v-icon icon="mdi-plus" size="18"/></button></div>
     <button class="remove" :disabled="locked" aria-label="Remove item" @click="lines=lines.filter(x=>x.key!==i.key)"><v-icon icon="mdi-delete-outline" size="19"/></button>
    </article>
    <p v-if="lines.length&&!loading&&!stock.check(lines)" class="notice" role="alert">{{l({lo:'Stock ບໍ່ພໍ ກວດຈຳນວນໃໝ່',th:'สต็อกไม่พอ ตรวจจำนวนอีกครั้ง',en:'Insufficient stock. Review quantity.'})}} <button @click="loadStock()">{{l({lo:'ກວດຄືນ',th:'ตรวจใหม่',en:'Retry'})}}</button></p>
    <div v-if="lines.length" class="payment">
     <div class="summary-row"><span>{{l({lo:'ລວມສິນຄ້າ',th:'รวมสินค้า',en:'Subtotal'})}}</span><b>{{money(subtotal)}}</b></div>
     <label class="summary-row" for="pos-discount">{{l({lo:'ສ່ວນຫຼຸດ',th:'ส่วนลด',en:'Discount'})}} · {{currency}}<NumericInput id="pos-discount" v-model.number="discount" :step="moneyStep" min="0" :max="subtotal" :disabled="locked"/></label>
     <div class="total"><span>{{l({lo:'ຍອດຊຳລະ',th:'ยอดชำระ',en:'Total due'})}}</span><strong>{{money(total)}}</strong></div>
     <p v-if="!amounts" class="pos-payment-warning" role="alert">{{currency==='LAK'?l({lo:'ເງິນກີບຕ້ອງເປັນຈຳນວນເຕັມ. ກວດຈຳນວນ ແລະສ່ວນຫຼຸດ.',th:'เงินกีบต้องเป็นจำนวนเต็ม ตรวจจำนวนและส่วนลด',en:'Kip must be whole numbers. Check quantities and discount.'}):l({lo:'ກວດຈຳນວນ ແລະສ່ວນຫຼຸດ (ສູງສຸດ 2 ຕຳແໜ່ງ).',th:'ตรวจจำนวนและส่วนลด (ไม่เกิน 2 ตำแหน่ง)',en:'Check quantities and money (up to 2 decimal places).'})}}</p>
     <p v-else-if="!currentPricesValid" class="pos-payment-warning" role="alert">{{l({lo:'ລາຄາສິນຄ້າປ່ຽນແລ້ວ. ເອົາລາຍການນັ້ນອອກ ແລະເລືອກໃໝ່.',th:'ราคาสินค้าเปลี่ยนแล้ว ลบรายการแล้วเลือกใหม่',en:'Product price changed. Remove the item and add it again.'})}}</p>
     <p v-if="paymentReview" class="pos-payment-warning" role="status" data-testid="payment-recheck">{{l({lo:'ລາຍການປ່ຽນແລ້ວ. ກວດເງິນຮັບຄືນກ່ອນອອກບິນ.',th:'รายการเปลี่ยนแล้ว ตรวจยอดเงินรับก่อนออกบิล',en:'Sale changed. Recheck the payment before issuing a receipt.'})}}</p>
     <div class="payment-method" role="group" :aria-label="l({lo:'ວິທີຊຳລະ',th:'วิธีชำระ',en:'Payment method'})"><button :aria-pressed="payment==='cash'" :disabled="locked" @click="payment='cash'"><v-icon icon="mdi-cash" size="22"/>{{l({lo:'ເງິນສົດ',th:'เงินสด',en:'Cash'})}}</button><button :aria-pressed="payment==='transfer'" :disabled="locked" @click="payment='transfer'"><v-icon icon="mdi-bank-transfer" size="22"/>{{l({lo:'ເງິນໂອນ',th:'เงินโอน',en:'Transfer'})}}</button></div>
     <template v-if="payment==='cash'"><label for="pos-cash">{{l({lo:'ຮັບເງິນ',th:'รับเงิน',en:'Cash received'})}} · {{currency}}</label><div class="cash"><NumericInput id="pos-cash" v-model.number="received" :step="moneyStep" min="0" :disabled="locked"/><button :disabled="locked||!amounts" @click="received=total">{{l({lo:'ພໍດີ',th:'พอดี',en:'Exact'})}}</button></div><div class="summary-row"><span>{{l({lo:'ເງິນທອນ',th:'เงินทอน',en:'Change'})}}</span><b>{{invalidTender||!amounts?'—':money(change)}}</b></div></template>
     <p v-else class="hint">{{l({lo:'ຢືນຢັນຫຼັງເຫັນເງິນເຂົ້າແລ້ວ',th:'ยืนยันหลังตรวจสอบเงินเข้าแล้ว',en:'Confirm only after payment is received.'})}}</p>
     <p v-if="invalidTender" class="pos-payment-warning" role="alert">{{currency==='LAK'?l({lo:'ເງິນສົດກີບຕ້ອງເປັນຈຳນວນເຕັມ.',th:'เงินสดกีบต้องเป็นจำนวนเต็ม',en:'Cash in Kip must be a whole number.'}):l({lo:'ໃສ່ຈຳນວນເງິນຮັບທີ່ຖືກຕ້ອງ.',th:'กรอกเงินรับให้ถูกต้อง',en:'Enter a valid cash amount.'})}}</p>
     <details><summary>{{l({lo:'ຂໍ້ມູນລູກຄ້າ (ບໍ່ບັງຄັບ)',th:'ข้อมูลลูกค้า (ไม่บังคับ)',en:'Customer (optional)'})}}</summary><label for="pos-name">{{l({lo:'ຊື່',th:'ชื่อ',en:'Name'})}}</label><input id="pos-name" v-model="customer" :disabled="locked"/><label for="pos-phone">{{l({lo:'ເບີໂທ',th:'เบอร์โทร',en:'Phone'})}}</label><input id="pos-phone" v-model="phone" type="tel" :disabled="locked"/></details>
    </div>
    <p v-if="error&&!pendingRequest" class="notice" role="alert">{{error}}</p>
    <label v-if="lines.length && payment==='transfer'" class="transfer-reference">{{l({lo:'ເລກອ້າງອີງເງິນໂອນທີ່ຮັບແລ້ວ',th:'เลขอ้างอิงเงินโอนที่ได้รับแล้ว',en:'Received bank transfer reference'})}}<input v-model="transferReference" type="text" maxlength="120" :disabled="locked" required></label><button v-if="lines.length&&!pendingRequest" class="checkout" :disabled="locked||!valid" @click="checkout"><v-icon icon="mdi-check-circle-outline" size="20"/>{{busy?l({lo:'ກຳລັງອອກບິນ...',th:'กำลังออกบิล...',en:'Issuing receipt…'}):pendingRequest?l({lo:'ກວດບິນເດີມອີກຄັ້ງ',th:'ลองบิลเดิมอีกครั้ง',en:'Retry same receipt'}):l({lo:'ຢືນຢັນຮັບເງິນ ແລະ ອອກບິນ',th:'ยืนยันรับเงินและออกบิล',en:'Confirm payment & issue receipt'})}}</button>
   </section>
  </div>
  <div v-if="screen==='catalog'&&count>0" class="mobile-cartbar"><div><small>{{count}} {{l({lo:'ອັນ',th:'ชิ้น',en:'items'})}}</small><strong>{{money(total)}}</strong></div><button :disabled="!count" @click="screen='cart'"><v-icon icon="mdi-cart-outline" size="20"/>{{l({lo:'ເບິ່ງບິນ',th:'ดูตะกร้า',en:'View cart'})}} <v-icon icon="mdi-chevron-right" size="20"/></button></div>
 </div>
</template>
<style scoped>
.pos-payment-warning{color:#845a11;font-size:13px;line-height:1.65;margin:7px 0}.stock-readiness{display:flex;align-items:center;justify-content:space-between;flex-wrap:wrap;gap:4px 10px;font-size:12px;color:var(--color-text-secondary);padding:8px 10px;background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:8px;margin:8px 0}.stock-readiness a{display:inline-flex;align-items:center;gap:2px;min-height:44px;color:var(--color-primary);text-decoration:none;font-weight:600}.stock-readiness strong{color:var(--color-text)}
.pos-page{max-width:1200px;margin:auto;padding:0;color:var(--color-text);font-variant-numeric:tabular-nums}.pos-header{display:flex;justify-content:space-between;align-items:center;gap:12px;margin:0 0 16px}.pos-header h1{font-size:1.5rem;margin:0;line-height:1.4;font-weight:750}.pos-header p{font-size:.85rem;margin:2px 0;color:var(--color-text-muted)}.pos-page a{color:var(--color-primary);font-weight:650;text-decoration:none}.history,.stock-link{display:inline-flex;align-items:center;gap:6px;min-height:44px;white-space:nowrap}.location{display:flex;align-items:center;gap:8px;margin-bottom:16px;min-width:0}.location label{white-space:nowrap;font-size:.85rem;font-weight:650}.pos-page input,.pos-page select{min-height:44px;border:1px solid var(--color-border);background:var(--color-surface);border-radius:8px;padding:8px 10px;width:100%;min-width:0;color:inherit;font:inherit}.pos-page input:focus-visible,.pos-page select:focus-visible,.pos-page button:focus-visible,.pos-page a:focus-visible{outline:2px solid var(--color-primary);outline-offset:2px}.location select{max-width:440px;flex:1}.pos-grid{display:grid;grid-template-columns:minmax(0,1fr) minmax(320px,390px);gap:18px;align-items:start}.catalog,.cart{min-width:0}.catalog{padding:0}.cart{background:var(--color-surface);border:1px solid var(--color-border);border-radius:12px;padding:16px}.search{display:flex;align-items:center;gap:8px;background:var(--color-surface);border:1px solid var(--color-border);border-radius:10px;padding:0 8px 0 12px}.search input{border:0;flex:1;padding-left:0}.search button,.sku-title button,.remove,.step button,.cash button,.add-more{border:0;background:transparent;color:var(--color-primary);min-width:44px;min-height:44px;display:inline-flex;justify-content:center;align-items:center;gap:4px}.categories{display:flex;gap:6px;overflow-x:auto;scrollbar-width:none;margin:10px 0}.categories button{border:1px solid var(--color-border);background:var(--color-surface);border-radius:8px;padding:8px 12px;min-height:44px;font:inherit;font-size:.875rem;white-space:nowrap;color:inherit}.categories button[aria-pressed=true],.mobile-switch button[aria-pressed=true],.payment-method button[aria-pressed=true]{background:var(--color-primary-soft,#eaf2ff);border-color:var(--color-primary);color:var(--color-primary);font-weight:700}.product-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(142px,1fr));gap:10px;margin:12px 0}.product{display:flex;flex-direction:column;align-items:start;text-align:left;position:relative;border:1px solid var(--color-border);border-radius:12px;padding:8px;gap:8px;background:var(--color-surface);color:inherit;overflow:hidden;min-height:140px}.product:hover:not(:disabled){border-color:var(--color-primary)}.product:disabled{cursor:default}.product-media{position:relative;width:100%;aspect-ratio:4/3;background:var(--color-background);border-radius:8px;display:grid;place-items:center;overflow:hidden;color:var(--color-text-muted)}.product img{position:absolute;inset:0;width:100%;height:100%;object-fit:contain}.product-copy{display:flex;flex-direction:column;width:100%;gap:3px;min-width:0}.product-copy strong{font-size:.9rem;line-height:1.4;overflow-wrap:anywhere}.product-copy small,.line small,.success small,.cart-head small,.empty small,.sku-option small{font-size:.8rem;color:var(--color-text-muted);display:block}.product-copy b{font-size:.95rem;line-height:1.5;max-width:100%;overflow-wrap:anywhere}.availability{color:var(--color-text-muted);font-size:.75rem;line-height:1.4}.availability.ok{color:#157347}.add-icon{position:absolute;right:8px;top:8px;border:1px solid var(--color-border);border-radius:8px;background:var(--color-surface);padding:3px;box-sizing:content-box;color:var(--color-primary)}.unavailable .add-icon{display:none}.unavailable .product-media{opacity:.65}.placeholder{min-height:160px;border-radius:12px;background:var(--color-border-subtle)}.stock-link{font-size:.875rem;margin-top:2px}.sku-select{background:var(--color-surface);border:1px solid var(--color-border);border-radius:12px;padding:12px;margin-top:12px}.sku-title{display:flex;justify-content:space-between;align-items:center}.sku-select p{font-size:.85rem;color:var(--color-text-muted);margin-bottom:8px}.sku-option{appearance:none;border:0;display:flex;width:100%;align-items:center;gap:10px;text-align:left;padding:10px 0;border-bottom:1px solid var(--color-border);background:transparent;color:inherit;min-height:52px}.sku-option:last-child{border-bottom:0}.sku-option:focus-visible{outline:2px solid var(--color-primary);outline-offset:-2px}.sku-option div{flex:1}.sku-option:disabled,.checkout:disabled{opacity:.45}.sku-option .v-icon{color:var(--color-primary)}.cart-head{display:flex;justify-content:space-between;align-items:center;gap:8px;padding-bottom:10px;border-bottom:1px solid var(--color-border)}.cart h2{font-size:1.1rem;margin:0}.add-more{display:none}.empty{display:flex;flex-direction:column;align-items:center;gap:8px;text-align:center;padding:32px 12px;color:var(--color-text-muted)}.empty strong{color:var(--color-text)}.line{border-bottom:1px solid var(--color-border);padding:12px 0;display:grid;grid-template-columns:minmax(0,1fr) auto;gap:6px 8px;align-items:center}.line-info{min-width:0;overflow-wrap:anywhere}.step{display:flex;align-items:center;gap:4px}.step input{width:56px;text-align:center;padding:4px}.step button,.cash button{border:1px solid var(--color-border);border-radius:8px}.step button:disabled{opacity:.35}.remove{justify-self:end;color:var(--color-text-muted)}.payment{padding-top:12px}.summary-row,.total{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:8px 0}.summary-row input{max-width:112px;text-align:right}.total{border-top:1px solid var(--color-border);font-size:1.125rem;font-weight:750;padding:12px 0}.total strong{color:var(--color-primary)}.payment-method{display:grid;grid-template-columns:1fr 1fr;gap:8px;margin:8px 0 12px}.payment-method button{border:1px solid var(--color-border);border-radius:8px;background:transparent;color:inherit;min-height:48px;display:flex;align-items:center;justify-content:center;gap:6px;font:inherit}.cash{display:flex;gap:8px;margin:6px 0}.cash button{padding:0 12px;white-space:nowrap}.payment label,.hint{font-size:.875rem}.payment details{margin:10px 0}.payment summary{min-height:44px;padding:12px 0;font-size:.85rem;cursor:pointer}.checkout{width:100%;min-height:48px;background:var(--color-primary);color:white;border-radius:10px;font-weight:700;margin-top:16px;display:flex;align-items:center;justify-content:center;gap:8px;padding:10px}.bad{color:#b42318!important}.notice{background:#fff4e5;color:#7a3410;border-radius:8px;padding:10px;font-size:.85rem;margin:8px 0}.notice button,.empty button{color:var(--color-primary);min-height:44px;text-decoration:underline;font-weight:650}.success{background:#ecfdf3;color:#126b42;padding:12px;border-radius:10px;margin-bottom:12px;display:flex;align-items:center;gap:10px}.success>div{flex:1;min-width:0;overflow-wrap:anywhere}.mobile-switch,.mobile-cartbar{display:none}
@media(max-width:760px){.pos-header h1{font-size:1.25rem}.pos-header p{font-size:.8rem}.location{flex-wrap:wrap;margin-bottom:10px;gap:6px}.location select{min-width:100%}.pos-grid{display:block}.mobile-switch{display:grid;grid-template-columns:1fr 1fr;border:1px solid var(--color-border);border-radius:10px;margin:10px 0 12px;padding:3px;gap:4px;background:var(--color-surface)}.mobile-switch button{display:flex;align-items:center;justify-content:center;gap:6px;min-height:44px;border:1px solid transparent;border-radius:8px;color:inherit;background:transparent;font-weight:650}.show-catalog .cart,.show-cart .catalog{display:none}.product-grid{grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}.product{padding:8px}.product-media{aspect-ratio:5/3}.product-copy b{font-size:.9rem}.cart{padding:12px}.add-more{display:inline-flex}.mobile-cartbar{display:flex;position:fixed;left:0;right:0;bottom:calc(var(--packdee-mobile-nav-height) + env(safe-area-inset-bottom));z-index:79;align-items:center;justify-content:space-between;gap:8px;padding:10px 16px;background:var(--color-surface);border-top:1px solid var(--color-border)}.mobile-cartbar small,.mobile-cartbar strong{display:block}.mobile-cartbar small{font-size:.75rem}.mobile-cartbar button{min-height:46px;padding:0 12px;border-radius:9px;background:var(--color-primary);color:white;display:flex;align-items:center;gap:5px;font-weight:700}.show-catalog:has(.mobile-cartbar){padding-bottom:75px}.show-cart{padding-bottom:8px}}
@media(min-width:641px) and (max-width:760px){.mobile-cartbar{bottom:0;left:72px}.show-catalog:has(.mobile-cartbar){padding-bottom:75px}}
.sale-availability{display:flex;align-items:center;gap:6px;min-width:0;margin:6px 0}
.sale-availability button{min-height:44px;border:1px solid var(--color-border);border-radius:22px;padding:0 12px;background:var(--color-surface);color:var(--color-text);font-size:13px;font-weight:650;white-space:nowrap}
.sale-availability button[aria-pressed=true]{background:var(--color-primary-soft,#eaf2ff);color:var(--color-primary);border-color:var(--color-primary)}
.sale-availability small{color:var(--color-text-muted);font-size:11px}
.product-grid{grid-template-columns:repeat(auto-fill,minmax(245px,1fr));gap:8px}
.product{display:grid;grid-template-columns:58px minmax(0,1fr) 22px;min-height:84px;align-items:center;padding:10px;gap:10px}
.product-media{width:58px;height:58px;aspect-ratio:1}
.product-copy strong{font-weight:700;font-size:.9rem}
.product-copy b{font-size:1rem;line-height:1.3;color:var(--color-primary);font-weight:750}
.product .add-icon{position:static;justify-self:end}
.product.unavailable .product-copy b{color:var(--color-text-muted)}
.mobile-cartbar button:disabled{opacity:.55;cursor:default}
@media(max-width:640px){
 .pos-header{margin-bottom:6px}.pos-header h1{font-size:1.2rem}.pos-header p{display:none}
 .location{margin-bottom:8px}.mobile-switch{display:none!important}
 .product-grid{grid-template-columns:1fr!important;gap:6px;margin:6px 0}
 .product{min-height:78px;grid-template-columns:56px minmax(0,1fr) 24px;padding:8px 10px}
 .product-media{width:56px;height:56px}
 .product-copy{gap:2px}.categories{margin:6px 0}
 .pos-page.show-catalog{padding-bottom:90px}
}
</style>
