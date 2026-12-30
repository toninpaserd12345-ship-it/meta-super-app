<script setup lang="ts">
import type {ItemsResponse, Product, ProductVariant, Warehouse, Order} from '~/types/automation'
definePageMeta({middleware:'auth'})
const {can,activeAccount}=useAuth()
const {l}=useLocale()
if(!can('pages:connect'))throw createError({statusCode:403,statusMessage:'POS permission required'})
const [{data:productData,refresh:refreshProducts},{data:warehouseData}]=await Promise.all([
  useApi<ItemsResponse<Product>>('/proxy/api/v1/products'),
  useApi<ItemsResponse<Warehouse>>('/proxy/api/v1/warehouses')
])
const warehouses=computed(()=> (warehouseData.value?.items||[]).filter(w=>w.isActive))
const products=computed(()=> (productData.value?.items||[]).filter(p=>p.status==='active'))
const warehouse=ref(warehouses.value.find(w=>w.isDefault)?.id||warehouses.value[0]?.id||'')
const search=ref('')
const results=computed(()=>products.value.filter(p=>[p.name,p.code,p.barcode,p.category].some(v=>v?.toLowerCase().includes(search.value.trim().toLowerCase()))))
type Line={productId:string;color:string;size:string;quantity:number;unitPrice:number;key:string}
const lines=ref<Line[]>([])
const stock=useCartStock()
const {balances,skuBalances,loading,failed}=stock
const selection=ref<Product>()
const choices=computed<ProductVariant[]>(()=>{
  try {const rows=JSON.parse(selection.value?.variants||'[]');if(Array.isArray(rows)&&rows.length)return rows}catch{return []}
  const p=selection.value;if(!p)return []
  return (p.colors?.split(',').map(v=>v.trim()).filter(Boolean)||['']).flatMap(color=>(p.sizes?.split(',').map(v=>v.trim()).filter(Boolean)||['']).map(size=>({color,size,quantity:p.quantity??0,price:p.salePrice??0})))
})
const currency=computed(()=>products.value.find(p=>p.id===lines.value[0]?.productId)?.currency||'LAK')
const subtotal=computed(()=>lines.value.reduce((a,i)=>a+i.quantity*i.unitPrice,0))
const discount=ref(0);const payment=ref<'cash'|'transfer'>('cash');const received=ref<number|null>(null)
const total=computed(()=>subtotal.value-Number(discount.value||0))
const customer=ref(''); const phone=ref(''); const error=ref(''); const busy=ref(false); const complete=ref<Order>()
let key=''
const ids=computed(()=>[...new Set(lines.value.map(i=>i.productId))].sort())
watch([ids,warehouse],()=>stock.refresh(ids.value,warehouse.value),{immediate:true})
watch(()=>activeAccount.value?.id,()=>{lines.value=[];selection.value=undefined;complete.value=undefined;warehouse.value='';key='';error.value=''})
watch(warehouses,w=>{if(!w.some(x=>x.id===warehouse.value))warehouse.value=w.find(x=>x.isDefault)?.id||w[0]?.id||''})
function add(p:Product,v:ProductVariant) {
  if(lines.value.length&&currency.value!==(p.currency||'LAK')){error.value='Use one currency per bill';return}
  const price=Number(v.price??p.salePrice);if(!(price>0)) {error.value='Set sale price first';return}
  const color=v.color==='-'?'':v.color;const size=v.size==='-'?'':v.size
  const found=lines.value.find(i=>i.productId===p.id&&i.color===color&&i.size===size)
  if(found){if(found.quantity<v.quantity)found.quantity++}
  else if(lines.value.length<30&&v.quantity>0)lines.value.push({productId:p.id,color,size,quantity:1,unitPrice:price,key:crypto.randomUUID()})
  selection.value=undefined
}
function select(p:Product){error.value='';selection.value=p;if(choices.value.length===1)add(p,choices.value[0]!)}
const product=(id:string)=>products.value.find(p=>p.id===id)
function variantLimit(i:Line) {
  const p=product(i.productId);if(!p)return 0
  try {const rows=JSON.parse(p.variants||'[]') as ProductVariant[];if(rows.length){const total=rows.find(v=>(v.color==='-'?'':v.color)===i.color&&(v.size==='-'?'':v.size)===i.size)?.quantity??0;return Math.min(total,skuBalances.value[i.productId]?.[stock.skuKey(i.color,i.size)]??total)}}catch{return 0}
  return Math.min(p.quantity??0,balances.value[i.productId]??p.quantity??0)
}
const valid=computed(()=>!!warehouse.value&&lines.value.length>0&&stock.check(lines.value)&&lines.value.every(i=>i.quantity<=variantLimit(i)&&i.unitPrice>0)&&Number.isFinite(discount.value)&&discount.value>=0&&total.value>=0&&(payment.value==='transfer'||(received.value??0)>=total.value))
const money=(n:number)=>new Intl.NumberFormat().format(n)+' '+currency.value
async function checkout(){
  if(!valid.value||busy.value)return
  busy.value=true;error.value=''
  const workspace=activeAccount.value?.id
  try{
    await stock.refresh(ids.value,warehouse.value)
    if(workspace!==activeAccount.value?.id||!valid.value)throw new Error('Stock changed. Review the cart.')
    if(!key)key=crypto.randomUUID()
    const order=await $fetch<Order>('/api/proxy/api/v1/orders',{method:'POST',retry:0,body:{pos:true,requestKey:key,confirmed:true,warehouseId:warehouse.value,customerName:customer.value.trim()||'Walk-in',customerPhone:phone.value.trim(),currency:currency.value,discount:Number(discount.value),shippingFee:0,paymentMethod:payment.value,paymentStatus:'paid',fulfillmentStatus:'delivered',deliveryCourier:'Store Pickup',items:lines.value.map(({key,...i})=>i)}})
    if(workspace!==activeAccount.value?.id)return
    complete.value=order;lines.value=[];key='';discount.value=0;received.value=null;customer.value='';phone.value=''
    clearApiCache('/proxy/api/v1/products');await refreshProducts()
  }catch(e:any){error.value=e?.data?.message||e?.statusMessage||e?.message||'Checkout failed. Check stock and retry the same cart.'}
  finally{busy.value=false}
}
</script>
<template>
  <div class="pos-page">
    <header class="pos-header"><div><h1>POS</h1><p>{{l({lo:'ຂາຍໜ້າຮ້ານ · ກວດ Stock ກ່ອນອອກບິນ',th:'ขายหน้าร้าน · ตรวจสต็อกก่อนออกบิล',en:'Counter sales · Check stock before checkout'})}}</p></div><NuxtLink to="/orders">{{l({lo:'ປະຫວັດບິນ',th:'ประวัติบิล',en:'Receipts'})}} ›</NuxtLink></header>
    <label class="location">{{l({lo:'ສາງ / ສາຂາ',th:'คลัง / สาขา',en:'Stock location'})}} <select v-model="warehouse" :disabled="busy"><option value="">—</option><option v-for="w in warehouses" :key="w.id" :value="w.id">{{w.name}}</option></select></label>
    <div v-if="complete" class="success"><strong>{{l({lo:'ອອກບິນສຳເລັດ',th:'ออกบิลสำเร็จ',en:'Sale complete'})}} #{{complete.orderNumber}}</strong> <NuxtLink :to="{path:'/orders',query:{order:complete.id}}">{{l({lo:'ເບິ່ງ / ພິມບິນ',th:'ดู / พิมพ์บิล',en:'View / print receipt'})}} ›</NuxtLink></div>
    <div class="pos-grid">
      <section class="catalog"><input v-model="search" :placeholder="l({lo:'ຄົ້ນຫາສິນຄ້າ, SKU, Barcode',th:'ค้นหาสินค้า SKU หรือบาร์โค้ด',en:'Search item, SKU or barcode'})" type="search"/>
        <div class="product-grid"><button v-for="p in results" :key="p.id" type="button" class="product" :disabled="busy||!warehouse||p.quantity===0" @click="select(p)"><img v-if="p.imageUrl" :src="p.imageUrl" alt="" loading="lazy"/><v-icon v-else icon="mdi-package-variant" size="36"/><span>{{p.name}}</span><small>{{p.code||p.barcode}} · {{p.quantity??'—'}} {{l({lo:'ຄົງເຫຼືອລວມ',th:'คงเหลือรวม',en:'total stock'})}}</small><strong>{{Number(p.salePrice||0).toLocaleString()}} {{p.currency||'LAK'}}</strong></button></div>
        <p v-if="!results.length">{{l({lo:'ບໍ່ພົບສິນຄ້າ',th:'ไม่พบสินค้า',en:'No products found'})}}</p>
        <NuxtLink to="/products">{{l({lo:'ຈັດການສິນຄ້າ / Stock',th:'จัดการสินค้า / สต็อก',en:'Manage products / stock'})}} ›</NuxtLink>
        <div v-if="selection" class="variant-picker"><strong>{{selection.name}}</strong><button v-for="v in choices" :key="v.color+':'+v.size" :disabled="v.quantity<=0" @click="add(selection!,v)">{{[v.color,v.size].filter(Boolean).join(' · ')||'Standard'}} · {{v.quantity}}</button><button @click="selection=undefined">Cancel</button></div>
      </section>
      <section class="cart"><h2>{{l({lo:'ລາຍການຂາຍ',th:'รายการขาย',en:'Cart'})}} ({{lines.length}})</h2><p v-if="!lines.length">{{l({lo:'ເລືອກສິນຄ້າເພື່ອເລີ່ມຂາຍ',th:'เลือกสินค้าเพื่อเริ่มขาย',en:'Select a product to start'})}}</p>
        <article v-for="i in lines" :key="i.key" class="line"><div><strong>{{product(i.productId)?.name}}</strong><small>{{[i.color,i.size].filter(Boolean).join(' · ')}} · {{money(i.unitPrice)}}</small><small :class="{bad:!loading&&(balances[i.productId]??0)<i.quantity}">{{l({lo:'Stock ສາງ',th:'สต็อกคลัง',en:'Location stock'})}}: {{loading?'…':balances[i.productId]??'—'}} · SKU: {{variantLimit(i)}}</small></div><div class="step"><button :disabled="busy||i.quantity<=1" @click="i.quantity--">−</button><input v-model.number="i.quantity" type="number" min="1" :disabled="busy" aria-label="Quantity"/><button :disabled="busy||i.quantity>=variantLimit(i)||!stock.check(lines.map(x=>x.key===i.key?{...x,quantity:x.quantity+1}:x))" @click="i.quantity++">+</button></div><strong>{{money(i.quantity*i.unitPrice)}}</strong><button :disabled="busy" aria-label="Remove item" @click="lines=lines.filter(x=>x.key!==i.key)">×</button></article>
        <p v-if="failed||lines.length&&!loading&&!stock.check(lines)" class="bad">{{l({lo:'Stock ບໍ່ພໍ ຫຼື ໂຫຼດບໍ່ໄດ້',th:'สต็อกไม่พอหรือโหลดไม่ได้',en:'Insufficient stock or balance unavailable'})}} <button @click="stock.refresh(ids,warehouse)">Retry</button></p>
        <label>{{l({lo:'ສ່ວນຫຼຸດ',th:'ส่วนลด',en:'Discount'})}}<input v-model.number="discount" type="number" min="0" :max="subtotal" :disabled="busy"/></label>
        <div class="total"><span>{{l({lo:'ຍອດຊຳລະ',th:'ยอดชำระ',en:'Total'})}}</span><strong>{{money(total)}}</strong></div>
        <label>{{l({lo:'ວິທີຊຳລະ',th:'วิธีชำระ',en:'Payment'})}}<select v-model="payment" :disabled="busy"><option value="cash">{{l({lo:'ເງິນສົດ',th:'เงินสด',en:'Cash'})}}</option><option value="transfer">{{l({lo:'ໄດ້ຮັບເງິນໂອນແລ້ວ',th:'ได้รับเงินโอนแล้ว',en:'Transfer received'})}}</option></select></label>
        <label v-if="payment==='cash'">{{l({lo:'ຮັບເງິນ',th:'รับเงิน',en:'Cash received'})}}<input v-model.number="received" type="number" min="0" :disabled="busy"/><small>{{l({lo:'ເງິນທອນ',th:'เงินทอน',en:'Change'})}}: {{money(Math.max(0,(received||0)-total))}}</small></label>
        <details><summary>{{l({lo:'ຂໍ້ມູນລູກຄ້າ (ບໍ່ບັງຄັບ)',th:'ข้อมูลลูกค้า (ไม่บังคับ)',en:'Customer (optional)'})}}</summary><input v-model="customer" placeholder="Name" :disabled="busy"/><input v-model="phone" type="tel" placeholder="Phone" :disabled="busy"/></details>
        <p v-if="error" class="bad" role="alert">{{error}}</p>
        <button class="checkout" :disabled="!valid||busy" @click="checkout">{{busy?'…':l({lo:'ຢືນຢັນຮັບເງິນ ແລະ ອອກບິນ',th:'ยืนยันรับเงินและออกบิล',en:'Confirm payment & issue receipt'})}}</button>
      </section>
    </div>
  </div>
</template>
<style scoped>
.pos-page{max-width:1180px;margin:auto;padding:16px;color:var(--color-text)}.pos-header{display:flex;justify-content:space-between;align-items:center;gap:12px;margin-bottom:16px}.pos-header h1{font-size:24px;margin:0}.pos-header p{font-size:13px;margin:4px 0;color:var(--color-text-muted)}.pos-page a{color:var(--color-primary);font-weight:600}.pos-grid{display:grid;grid-template-columns:minmax(0,1fr) minmax(320px,380px);gap:16px;align-items:start}.catalog,.cart{background:var(--color-surface);border:1px solid var(--color-border);border-radius:12px;padding:16px;min-width:0}.pos-page input,.pos-page select{min-height:44px;border:1px solid var(--color-border);background:var(--color-surface);border-radius:8px;padding:8px;width:100%;color:inherit;font:inherit}.location{display:flex;align-items:center;gap:12px;margin-bottom:16px}.location select{max-width:340px}.product-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(128px,1fr));gap:10px;margin:14px 0}.product{display:flex;flex-direction:column;align-items:start;text-align:left;border:1px solid var(--color-border);border-radius:10px;padding:10px;gap:5px;background:transparent;color:inherit;overflow:hidden}.product img{width:100%;aspect-ratio:4/3;object-fit:contain;border-radius:6px}.product small,.line small{font-size:12px;color:var(--color-text-muted);display:block}.product:disabled,.checkout:disabled{opacity:.45}.cart h2{font-size:18px;margin:0 0 12px}.line{border-bottom:1px solid var(--color-border);padding:12px 0;display:grid;grid-template-columns:1fr auto;gap:8px;align-items:center}.step{display:flex;align-items:center;gap:4px}.step input{width:56px;text-align:center;padding:4px}.step button,.line>button,.variant-picker button{border:1px solid var(--color-border);border-radius:8px;min-width:44px;min-height:44px;background:transparent;color:inherit}.cart label{display:block;margin:12px 0}.total{display:flex;align-items:center;justify-content:space-between;border-top:1px solid var(--color-border);padding-top:12px;font-size:18px}.checkout{width:100%;min-height:48px;background:var(--color-primary);color:white;border-radius:10px;font-weight:700;margin-top:16px}.bad{color:#b42318!important;font-size:13px}.success{background:#ecfdf3;color:#126b42;padding:12px;border-radius:10px;margin-bottom:12px;display:flex;flex-wrap:wrap;gap:10px}.variant-picker{display:flex;flex-wrap:wrap;align-items:center;gap:8px;padding:12px}.variant-picker button{padding:8px}@media(max-width:720px){.pos-page{padding:12px 12px 100px}.pos-grid{grid-template-columns:1fr}.product-grid{grid-template-columns:repeat(2,minmax(0,1fr))}.catalog,.cart{padding:12px}.pos-header{align-items:start}}
</style>
