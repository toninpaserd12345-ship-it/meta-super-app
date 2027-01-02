<script setup lang="ts">
import { detailHistoryMarker, detailHistoryBack } from '~/config/navigation'
import { businessDateKey, formatBusinessDateTime, formatBusinessTime } from "~/utils/business-time"
import {parseOwnerOrderScope,matchesOwnerOrderScope,parseOpenOrderScope,matchesOpenOrderScope} from "~/utils/owner-order-scope"
import {packingLane,packingLabels,scheduledDispatchDate,matchesDispatchDate} from '~/utils/order-packing'
import {checkoutErrorCode} from "~/utils/pos-recovery"
import {manualRecoveryKey,restoreManualOrder,clearRejectedManual,type PendingManualOrder} from "~/utils/manual-order-recovery"
import { validOrderPhone } from "~/utils/order-phone"
import { compactAddress, addressAfterRoute, openParcelLabels, closeParcelLabels, validCarrierTracking, requiresAnousithTracking, labelPackingItems, type ParcelLabel } from '~/utils/parcel-label'
import { customerNotice, officialNoticeBill } from '~/utils/customer-notice'
import { cancellationBlock } from '~/utils/order-cancellation'
import { orderReceiptEvidence, receiptShowSubtotal, receiptMethodLabel, receiptCashTender } from "~/utils/order-receipt-evidence"
import { conversationKey, platformLabel } from "~/utils/chat-channel"
import { supportsAutomaticShipping, shippingChoices } from "~/utils/shipping-providers"
import {carrierStatusKey,carrierStatusLabels} from "~/utils/carrier-status"
import { describeAnousithError } from "~/utils/anousith-error"
import type { ItemsResponse, MetaPage, Order, OrderItem, Product, Warehouse } from '~/types/automation'

definePageMeta({ middleware: 'auth' })

const { can, activeAccount, user } = useAuth()
const { l, locale } = useLocale()

if (!can('orders:read')) {
  throw createError({ statusCode: 403, statusMessage: 'You do not have permission to view Orders.' })
}

const [
  { data: ordersData, pending, error, refresh },
  { data: warehousesData, refresh: refreshWarehouses },
  { data: productsData },
  { data: pagesData },
] = await Promise.all([
  useApi<ItemsResponse<Order>>('/proxy/api/v1/orders'),
  useApi<ItemsResponse<Warehouse>>('/proxy/api/v1/warehouses',{clientCacheTtl:0}),
  useApi<ItemsResponse<Product>>('/proxy/api/v1/products'),
  useApi<ItemsResponse<MetaPage>>('/proxy/api/v1/meta/pages?source=saved',{immediate:can('pages:read')}),
])

const orders = computed(() => ordersData.value?.items || [])
const warehouses = computed(() => warehousesData.value?.items || [])
const products = computed(() => productsData.value?.items || [])
const pages = computed(() => pagesData.value?.items || [])

function getPageName(pageId?: string) {
  if (!pageId) return ''
  return pages.value.find((p) => p.id === pageId)?.name || pageId
}

const activeTab = ref<string>('packing')
const dispatchFilter=ref(businessDateKey())
const packingBusy=ref<string>()
async function updatePacking(o:Order,action:'pack'|'unpack'|'handoff'|'schedule',dispatchDate?:string){
 const workspace=activeAccount.value?.id
 if(!workspace||packingBusy.value||!can('orders:update'))return
 packingBusy.value=o.id
 try{await $fetch('/api/proxy/api/v1/orders/'+encodeURIComponent(o.id)+'/packing',{method:'PUT',retry:0,headers:{'X-Packdee-Workspace':workspace},body:{action,...(dispatchDate?{dispatchDate}:{})}});if(activeAccount.value?.id===workspace){await refresh();if(selectedOrder.value?.id===o.id)selectedOrder.value=orders.value.find(row=>row.id===o.id)||selectedOrder.value}}
 catch{if(activeAccount.value?.id===workspace){noticeType.value='error';notice.value=l({lo:'ອັບເດດການແພັກບໍ່ສຳເລັດ. ກວດຄືນໃໝ່.',th:'อัปเดตการแพ็กไม่สำเร็จ ตรวจสอบอีกครั้ง',en:'Packing update failed. Refresh to check.'})}}
 finally{packingBusy.value=undefined}
}
const unpaidPickup=ref<{workspace:string;id:string}>()
const unpaidPickupOrder=computed(()=>unpaidPickup.value?.workspace===activeAccount.value?.id?orders.value.find(o=>o.id===unpaidPickup.value?.id):undefined)
watch(()=>activeAccount.value?.id,()=>{unpaidPickup.value=undefined})
function requestHandoff(order:Order){
 if(order.deliveryCourier==='Store Pickup'&&order.paymentStatus==='unpaid'&&order.totalAmount>0&&activeAccount.value?.id){
  unpaidPickup.value={workspace:activeAccount.value.id,id:order.id}
  return
 }
 void updatePacking(order,'handoff')
}
function confirmUnpaidPickup(){
 const order=unpaidPickupOrder.value
 unpaidPickup.value=undefined
 if(order&&packingLane(order)==='packed')void updatePacking(order,'handoff')
}
function reviewPickupPayment(){
 const order=unpaidPickupOrder.value
 unpaidPickup.value=undefined
 if(order&&can('pages:connect')){openStatusModal(order);editMode.value='payment'}
}
const orderPaymentFilter = ref('all')
const searchQuery = ref('')
const billRoute=useRoute(),billRouter=useRouter()
const reportMode=computed(()=>billRoute.query.report==='1')
const registryLabels={awaiting:{lo:'ລໍສາຂາຮັບ',th:'รอสาขารับ',en:'Awaiting branch'},origin:{lo:'ຕົ້ນທາງຮັບແລ້ວ',th:'ต้นทางรับแล้ว',en:'Origin accepted'},transit:{lo:'ກຳລັງຂົນສົ່ງ',th:'กำลังขนส่ง',en:'In transit'},destination:{lo:'ຮອດປາຍທາງ',th:'ถึงปลายทาง',en:'At destination'},delivered:{lo:'ສົ່ງສຳເລັດ',th:'ส่งสำเร็จ',en:'Delivered'},returning:{lo:'ຕີກັບ',th:'ตีกลับ',en:'Returns'},review:{lo:'ກວດສອບ Sync',th:'ตรวจสอบซิงก์',en:'Verify sync'}}
const registryFilter=computed(()=>typeof billRoute.query.registry==='string'&&['awaiting','origin','transit','destination','delivered','returning','review'].includes(billRoute.query.registry)?billRoute.query.registry:'')
const reportScope=computed(()=>reportMode.value?parseOwnerOrderScope(billRoute.query,businessDateKey()):null)
const overdueScope=computed(()=>billRoute.query.work==='overdue'?parseOpenOrderScope(billRoute.query):{before:Date.now()-3*86400000,warehouse:''})
function clearRegistryScope(){const query={...billRoute.query};delete query.registry;query.work='all';void billRouter.replace({path:billRoute.path,query})}
function clearReportScope(){
 const query={...billRoute.query}
 for(const key of ['report','from','through','currency','channel','warehouse','work','before','registry'])delete query[key]
 void billRouter.replace({path:billRoute.path,query})
}
const billView=computed<'orders'|'bills'>({
 get:()=>billRoute.query.view==='bills'?'bills':'orders',
 set:(value)=>{const query={...billRoute.query};if(value==='bills')query.view='bills';else delete query.view;void billRouter.replace({path:billRoute.path,query})}
})
const posReceiptHistory=computed(()=>billView.value==='bills'&&billRoute.query.origin==='pos')
const billViews=computed(()=>[{value:'orders' as const,label:l({lo:'ອໍເດີ',th:'ออเดอร์',en:'Orders'})},{value:'bills' as const,label:l({lo:'ບິນທັງໝົດ',th:'บิลทั้งหมด',en:'All bills'})}])
const selectedWarehouseFilter = ref<string>('all')
const orderChannelFilter=ref('all')
const orderPageFilter=ref('all')
const orderCarrierFilter=ref('all')
const orderOriginFilter=ref('all')
const advancedFilters=ref(false)
const extraFilterCount=computed(()=>[orderCarrierFilter.value,orderChannelFilter.value,orderPageFilter.value,orderOriginFilter.value,selectedWarehouseFilter.value,orderPaymentFilter.value].filter(value=>value!=='all').length+(activeTab.value!=='all'&&!lanes.includes(activeTab.value as typeof lanes[number])?1:0))
const orderChannelKey=(o:Order)=>o.customerPlatform||(o.origin==='pos'?'pos':'unknown')
const orderOriginLabel=(o:Order)=>o.origin==='carrier_import'?l({lo:'ນຳເຂົ້າຈາກບິນຂົນສົ່ງ',th:'นำเข้าจากบิลขนส่ง',en:'Carrier bill import'}):o.origin==='pos'?'POS':o.origin==='manual'?l({lo:'ສ້າງເອງໃນ Packdee',th:'สร้างใน Packdee',en:'Packdee manual'}):o.origin==='customer_checkout'?l({lo:'ລູກຄ້າສັ່ງເອງ',th:'ลูกค้าสั่งเอง',en:'Customer checkout'}):o.origin==='live_chat'?'Live Chat':platformLabel(o.customerPlatform)
const orderPageOptions=computed(()=>[...new Set(orders.value.filter(o=>orderChannelFilter.value==='all'||orderChannelKey(o)===orderChannelFilter.value).map(o=>o.pageId).filter((id):id is string=>!!id))].map(id=>({id,name:getPageName(id)})))
watch(orderChannelFilter,()=>{orderPageFilter.value='all'})

useListViewMemory('orders',()=>({tab:activeTab.value,date:dispatchFilter.value,today:businessDateKey(),search:searchQuery.value,warehouse:selectedWarehouseFilter.value,payment:orderPaymentFilter.value,channel:orderChannelFilter.value,page:orderPageFilter.value,carrier:orderCarrierFilter.value,origin:orderOriginFilter.value,advanced:advancedFilters.value}),state=>{
 activeTab.value=state.tab;dispatchFilter.value=state.date===state.today?businessDateKey():state.date
 searchQuery.value=state.search;selectedWarehouseFilter.value=state.warehouse;orderPaymentFilter.value=state.payment
 orderChannelFilter.value=state.channel;orderCarrierFilter.value=state.carrier;orderOriginFilter.value=state.origin;advancedFilters.value=state.advanced
 void nextTick(()=>{orderPageFilter.value=state.page})
})
const notice = ref('')
const noticeType = ref<'success' | 'error'>('success')

// Create Order Dialog
const createDialog = ref(false)
const creating = ref(false)
let createRequestKey=""
const manualStep=ref<1|2>(1)
const manualStepTitle=ref<HTMLElement>()
const manualDraft=useDraftStockReservation()
const {busy:manualHoldBusy}=manualDraft
async function changeManualStep(step:1|2){
 if(creating.value||pendingManualOrder.value||manualHoldBusy.value||step===manualStep.value)return
 notice.value=""
 try{
  if(step===2){
   const workspace=activeAccount.value?.id
   if(!workspace||!orderForm.warehouseId||!orderForm.items.length||!manualStock.check(orderForm.items))return
   const result=await manualDraft.acquire(workspace,orderForm.warehouseId,orderForm.items)
   if(!result)return
   if(workspace!==activeAccount.value?.id||!createDialog.value){await manualDraft.release();return}
   orderForm.reservationId=result.id;orderForm.reservationExpiresAt=result.expiresAt
  }else{
   if(!await manualDraft.release())throw new Error("Could not release draft; try again.")
   orderForm.reservationId="";orderForm.reservationExpiresAt=""
   await manualStock.refresh(manualIds.value,orderForm.warehouseId)
  }
  manualStep.value=step;nextTick(()=>manualStepTitle.value?.focus())
 }catch(e:any){noticeType.value="error";notice.value=e?.data?.error||e?.message||"Stock unavailable"}
}
watch(createDialog,open=>{if(!open&&!pendingManualOrder.value){void manualDraft.release();orderForm.reservationId="";orderForm.reservationExpiresAt=""}})

const pendingManualOrder=shallowRef<PendingManualOrder>()
const manualRecoveryReady=ref(false)
const manualRecoveryError=ref(false)
const manualScope=computed(()=>({workspace:activeAccount.value?.id||'',actor:user.value?.id==null?'':String(user.value.id)}))
function restorePendingManual(){
 manualRecoveryReady.value=false;manualRecoveryError.value=false;pendingManualOrder.value=undefined
 const {workspace,actor}=manualScope.value
 if(!workspace||!actor||!can('orders:create')||!import.meta.client)return
 try{pendingManualOrder.value=restoreManualOrder(sessionStorage.getItem(manualRecoveryKey(workspace,actor)),workspace,actor)??undefined;manualRecoveryReady.value=true}
 catch{manualRecoveryError.value=true}
}
function persistManual(p:PendingManualOrder){
 try{sessionStorage.setItem(manualRecoveryKey(p.workspace,p.actor),JSON.stringify(p));pendingManualOrder.value=p;return true}catch{return false}
}
function clearManual(p:PendingManualOrder){
 try{sessionStorage.removeItem(manualRecoveryKey(p.workspace,p.actor))}catch{}
 if(manualScope.value.workspace===p.workspace&&manualScope.value.actor===p.actor)pendingManualOrder.value=undefined
}
onMounted(restorePendingManual)
watch(()=>[manualScope.value.workspace,manualScope.value.actor],()=>{createDialog.value=false;restorePendingManual()})
const pendingManualSummary=computed(()=>{
 const p=pendingManualOrder.value?.payload
 if(!p)return ''
 const items=p.items as Array<{quantity:number}>
 return items.reduce((n,i)=>n+i.quantity,0)+' · '+formatMoney(Number(p.totalAmount||0),String(p.currency||'LAK'))
})
async function closePendingReservation(){
 const p=pendingManualOrder.value
 if(!p||creating.value||!can('orders:create')||!p.payload.reservationId||p.workspace!==manualScope.value.workspace||p.actor!==manualScope.value.actor)return
 creating.value=true
 try{
  if(!p.reservationClosed){
   await $fetch('/api/proxy/api/v1/stock-reservations/'+encodeURIComponent(String(p.payload.reservationId)),{method:'DELETE',retry:0,headers:{'X-Packdee-Workspace':p.workspace}})
   if(p.workspace!==manualScope.value.workspace||p.actor!==manualScope.value.actor)return
   if(!persistManual({...p,reservationClosed:true}))throw new Error('Unable to save reservation result')
  }
 }catch{
  noticeType.value='error';notice.value=l({lo:'ປິດການຈອງຍັງບໍ່ແນ່ນອນ. ຢ່າສ້າງອໍເດີຊ້ຳ.',th:'ยังไม่ยืนยันการปิดจอง อย่าสร้างออเดอร์ซ้ำ',en:'Reservation closure unconfirmed. Do not create a duplicate order.'});return
 }finally{creating.value=false}
 await submitCreateOrder()
}

interface OrderFormItem {
  productId: string
  productCode: string
  productName: string
  productImage: string
  color?: string
  size?: string
  quantity: number
  unitPrice: number
}

const orderForm = reactive<{
  pageId: string
  reservationId: string
  reservationExpiresAt: string
  warehouseId: string
  shippingOriginBranchId: string
  rememberOrigin: boolean
  customerName: string
  customerPhone: string
  customerAddress: string
  shippingFee: number
  discount: number
  currency: string
  paymentStatus: 'unpaid' | 'paid'
  paymentMethod: string
  prepaidAmount: number
  codAmount: number
  deliveryCourier: string
  deliveryTracking: string
  notes: string
  items: OrderFormItem[]
}>({
  pageId: '',reservationId:'',reservationExpiresAt:'',
  warehouseId: '',
  shippingOriginBranchId:'',rememberOrigin:false,
  customerName: '',
  customerPhone: '',
  customerAddress: '',
  shippingFee: 0,
  discount: 0,
  currency: 'LAK',
  paymentStatus: 'unpaid',
  paymentMethod: 'COD',
  prepaidAmount: 0,
  codAmount: 0,
  deliveryCourier: '',
  deliveryTracking: '',
  notes: '',
  items: [],
})

// Selected Product for adding to line items
const selectedProductToAdd = ref<Product | null>(null)
const selectedColorToAdd = ref<string>('')
const selectedSizeToAdd = ref<string>('')

const availableColorsForSelected = computed(() => {
  if (!selectedProductToAdd.value?.colors) return []
  return selectedProductToAdd.value.colors.split(',').map((s) => s.trim()).filter(Boolean)
})

const availableSizesForSelected = computed(() => {
  if (!selectedProductToAdd.value?.sizes) return []
  return selectedProductToAdd.value.sizes.split(',').map((s) => s.trim()).filter(Boolean)
})

watch(selectedProductToAdd, (p) => {
  if (p) {
    const cList = (p.colors || '').split(',').map((s) => s.trim()).filter(Boolean)
    const sList = (p.sizes || '').split(',').map((s) => s.trim()).filter(Boolean)
    selectedColorToAdd.value = cList[0] || ''
    selectedSizeToAdd.value = sList[0] || ''
  } else {
    selectedColorToAdd.value = ''
    selectedSizeToAdd.value = ''
  }
})

// Order Detail / Receipt Modal
const receiptDialog = ref(false)
const selectedOrder = ref<Order | null>(null)
const recipientEditing=ref(false),recipientBusy=ref(false),recipientError=ref('')
const recipientForm=reactive({customerName:'',customerPhone:'',customerAddress:'',updatedAt:''})
const canEditRecipient=computed(()=>{
 const o=selectedOrder.value
 return !!o&&can('orders:update')&&['pending','confirmed'].includes(o.fulfillmentStatus)&&!['pos','carrier_import'].includes(o.origin||'')&&!o.dispatchHandoffAt&&!o.carrierOriginReceivedAt&&!o.carrierSyncState&&!o.carrierSubmittedAt&&!o.carrierParcelId&&!o.deliveryTracking&&!o.labelUrl
})
watch(()=>[selectedOrder.value?.id,activeAccount.value?.id,receiptDialog.value],()=>{recipientEditing.value=false;recipientError.value=''})
function editRecipient(){
 const o=selectedOrder.value
 if(!o||!canEditRecipient.value)return
 Object.assign(recipientForm,{customerName:o.customerName,customerPhone:o.customerPhone,customerAddress:o.customerAddress,updatedAt:o.updatedAt})
 itemEditing.value=false;recipientError.value='';recipientEditing.value=true
}
async function saveRecipient(){
 const o=selectedOrder.value,workspace=activeAccount.value?.id
 if(!o||!workspace||recipientBusy.value||!canEditRecipient.value||!recipientForm.customerName.trim()||!recipientForm.customerPhone.trim())return
 recipientBusy.value=true;recipientError.value=''
 try{
  const saved=await $fetch<Order>('/api/proxy/api/v1/orders/'+encodeURIComponent(o.id)+'/recipient',{method:'PUT',retry:0,headers:{'X-Packdee-Workspace':workspace},body:{...recipientForm}})
  if(activeAccount.value?.id!==workspace||selectedOrder.value?.id!==o.id)return
  selectedOrder.value=saved;recipientEditing.value=false;clearReceiptPDF()
  noticeType.value='success';notice.value=l({lo:'ບັນທຶກຜູ້ຮັບແລ້ວ',th:'บันทึกผู้รับแล้ว',en:'Recipient updated'})
  await refresh()
 }catch{
  if(activeAccount.value?.id===workspace&&selectedOrder.value?.id===o.id){
   recipientError.value=l({lo:'ບັນທຶກບໍ່ໄດ້. ກວດເບີໂທ ແລະໂຫຼດອໍເດີໃໝ່ກ່ອນລອງອີກ.',th:'บันทึกไม่ได้ ตรวจเบอร์และโหลดออเดอร์ใหม่ก่อนลองอีกครั้ง',en:'Could not save. Check phone and reload the order before retrying.'})
  }
 }finally{recipientBusy.value=false}
}
type AmendLine={itemId?:string;productId:string;productName:string;color:string;size:string;quantity:number;unitPrice:number}
const itemEditing=ref(false),itemBusy=ref(false),itemError=ref(''),itemRevision=ref('')
const amendLines=ref<AmendLine[]>([])
const amendProduct=ref<Product|null>(null),amendVariant=ref('')
const amendStock=useCartStock()
const canEditItems=computed(()=>{const o=selectedOrder.value;return canEditRecipient.value&&!!o&&o.paymentStatus==='unpaid'&&!o.prepaidAmount&&o.cashReceived==null&&!o.codMerchantAdvanceLak&&!o.codRecordedGrossLak&&!o.codRecordedNetLak&&o.codTransferStatus!=='transferred'&&o.orderNoticeState!=='attempted'})
const amendProducts=computed(()=>products.value.filter(p=>p.status==='active'&&(p.currency||'LAK')===selectedOrder.value?.currency))
const amendVariants=computed<{value:string;title:string;price:number}[]>(()=>{
 const p=amendProduct.value
 if(!p)return []
 try{
  const rows=JSON.parse(p.variants||'[]')
  if(rows.length)return rows.filter((v:any)=>!v.disabled).map((v:any)=>({value:JSON.stringify([v.color==='-'?'':v.color||'',v.size==='-'?'':v.size||'']),title:[v.color,v.size].filter(x=>x&&x!=='-').join(' · ')||p.name,price:Number(v.price??p.salePrice)})).filter((v:any)=>v.price>0)
 }catch{return []}
 const colors=p.colors?.split(',').map(x=>x.trim()).filter(Boolean)||[],sizes=p.sizes?.split(',').map(x=>x.trim()).filter(Boolean)||[]
 return (colors.length?colors:['']).flatMap(color=>(sizes.length?sizes:['']).map(size=>({value:JSON.stringify([color,size]),title:[color,size].filter(Boolean).join(' · ')||p.name,price:Number(p.salePrice)}))).filter(v=>v.price>0)
})
watch(amendProduct,()=>{amendVariant.value=amendVariants.value.length===1?amendVariants.value[0]!.value:''})
watch(()=>[selectedOrder.value?.id,activeAccount.value?.id,receiptDialog.value],()=>{itemEditing.value=false;itemError.value='';amendProduct.value=null;amendLines.value=[]})
function openItemAmendment(){
 const o=selectedOrder.value;if(!o||!canEditItems.value)return
 recipientEditing.value=false
 amendLines.value=o.items.map(x=>({itemId:x.id,productId:x.productId,productName:x.productName,color:x.color||'',size:x.size||'',quantity:x.quantity,unitPrice:x.unitPrice}))
 itemRevision.value=o.updatedAt;itemEditing.value=true;itemError.value='';void amendStock.refreshLocation(o.warehouseId)
}
function addAmendLine(){
 const p=amendProduct.value,v=amendVariants.value.find(x=>x.value===amendVariant.value)
 if(!p||!v)return
 const [color,size]=JSON.parse(v.value)
 const same=amendLines.value.find(x=>x.productId===p.id&&x.color===color&&x.size===size&&x.unitPrice===v.price)
 if(same)same.quantity++
 else amendLines.value.push({productId:p.id,productName:p.name,color,size,quantity:1,unitPrice:v.price})
 amendProduct.value=null
}
function amendAvailable(line:AmendLine){
 const available=amendStock.available(line)
 if(available===undefined)return undefined
 return available+(selectedOrder.value?.items||[]).filter(x=>x.productId===line.productId&&amendStock.skuKey(x.color,x.size)===amendStock.skuKey(line.color,line.size)).reduce((n,x)=>n+x.quantity,0)
}
const amendStockOK=computed(()=>{
 if(!amendLines.value.length||amendStock.loading.value||amendStock.failed.value)return false
 const productCounts=new Map<string,number>(),skuCounts=new Map<string,number>()
 for(const x of amendLines.value){
  if(!Number.isInteger(x.quantity)||x.quantity<=0||amendAvailable(x)===undefined)return false
  const k=x.productId+amendStock.skuKey(x.color,x.size)
  const n=(skuCounts.get(k)||0)+x.quantity
  if(n>(amendAvailable(x)??0))return false
  skuCounts.set(k,n);productCounts.set(x.productId,(productCounts.get(x.productId)||0)+x.quantity)
 }
 return [...productCounts].every(([id,n])=>n<=(amendStock.balances.value[id]??-1)+(selectedOrder.value?.items||[]).filter(x=>x.productId===id).reduce((t,x)=>t+x.quantity,0))
})
const amendTotal=computed(()=>amendLines.value.reduce((n,x)=>n+x.quantity*x.unitPrice,0)+(selectedOrder.value?.shippingFee||0)-(selectedOrder.value?.discount||0))
async function saveItemAmendment(){
 const o=selectedOrder.value,workspace=activeAccount.value?.id
 if(!o||!workspace||!canEditItems.value||!amendStockOK.value||amendTotal.value<0||itemBusy.value)return
 itemBusy.value=true;itemError.value=''
 try{
  const saved=await $fetch<Order>('/api/proxy/api/v1/orders/'+encodeURIComponent(o.id)+'/items',{method:'PUT',retry:0,headers:{'X-Packdee-Workspace':workspace},body:{updatedAt:itemRevision.value,items:amendLines.value.map(({productName,...line})=>line)}})
  if(activeAccount.value?.id!==workspace||selectedOrder.value?.id!==o.id)return
  selectedOrder.value=saved;itemEditing.value=false;clearReceiptPDF();noticeType.value='success';notice.value=l({lo:'ແກ້ສິນຄ້າແລະ Stock ແລ້ວ',th:'แก้สินค้าและสต็อกแล้ว',en:'Items and stock updated'})
  try{await refresh()}catch{}
 }catch{if(activeAccount.value?.id===workspace&&selectedOrder.value?.id===o.id)itemError.value=l({lo:'ບັນທຶກບໍ່ໄດ້. ກວດ Stock, ລາຄາ ຫຼືເປີດບິນໃໝ່.',th:'บันทึกไม่ได้ ตรวจสต็อก ราคา หรือเปิดบิลใหม่',en:'Unable to save. Check stock, pricing or reopen the order.'})}
 finally{itemBusy.value=false}
}
const receiptEvidence = computed(()=> selectedOrder.value ? orderReceiptEvidence(selectedOrder.value,supportsAutomaticShipping(selectedOrder.value.deliveryCourier)) : null)
const copiedReceipt = ref(false)
const printingReceipt=ref(false)
const receiptPDFUrl=ref('')
const receiptPDFFilename=ref('')
function clearReceiptPDF(){if(receiptPDFUrl.value)URL.revokeObjectURL(receiptPDFUrl.value);receiptPDFUrl.value=''}
onBeforeUnmount(clearReceiptPDF)

// Shop / Sender Information for Waybill & Receipt Printing
const senderShopName = ref('')
const senderShopPhone = ref('')
const senderShopAddress = ref('')
const senderSavedNotice = ref(false)
const pdfReceiptRevision=computed(()=>JSON.stringify([selectedOrder.value,activeAccount.value?.id,user.value?.id,locale.value,receiptDialog.value,senderShopName.value,senderShopPhone.value,senderShopAddress.value]))
watch(pdfReceiptRevision,clearReceiptPDF)
const receiptCash=computed(()=>selectedOrder.value?receiptCashTender(selectedOrder.value):null)

function senderKey(o?:Order|null){return ['packdee:receipt',activeAccount.value?.id||'',o?.warehouseId||'',o?.pageId||''].join(':')}
function initSenderInfo(order?: Order | null) {
  // An in-store sale has no Meta source. Never choose another Page or made-up phone.
  let saved:{name?:string;phone?:string;address?:string}={}
  if(import.meta.client)try{saved=JSON.parse(localStorage.getItem(senderKey(order))||'{}')}catch{}
  const location=order?.warehouse||warehouses.value.find(w=>w.id===order?.warehouseId)
  const page=order?.pageId?pages.value.find(p=>p.id===order.pageId):undefined
  senderShopName.value=page?.name||saved.name||(location?.type==='shop'?location.name:'')||activeAccount.value?.name||location?.name||''
  senderShopPhone.value=location?.phone||saved.phone||''
  senderShopAddress.value=location?.address||saved.address||''
}
function saveSenderAsDefault(){
  if(import.meta.client&&activeAccount.value?.id)localStorage.setItem(senderKey(waybillOrder.value||selectedOrder.value),JSON.stringify({name:senderShopName.value.trim(),phone:senderShopPhone.value.trim(),address:senderShopAddress.value.trim()}))
  senderSavedNotice.value=true;setTimeout(()=>{senderSavedNotice.value=false},2500)
}

function applyPageToSender(p: MetaPage) {
  senderShopName.value = p.name
}

function applyWarehouseToSender(w: Warehouse) {
  senderShopName.value = w.name
  senderShopPhone.value = w.phone||''
  senderShopAddress.value = w.address||''
}

// Packdee Packing Label Printing Modal
const waybillDialog = ref(false)
const waybillOrder = ref<Order | null>(null)

function printableOrder(order: Order) {
  return order.origin!=='pos' && !!order.deliveryCourier && order.deliveryCourier!=='Store Pickup' &&
    ['pending','confirmed','shipping'].includes(order.fulfillmentStatus) &&
    (!requiresAnousithTracking(order.deliveryCourier) || (order.carrierRegistryVerified===true &&order.carrierSyncState==='synced' && validCarrierTracking(order.deliveryTracking)))
}
function orderLabel(order: Order, useCurrentSender=false): ParcelLabel {
  if(!printableOrder(order))throw new Error('Unverified or unavailable shipping label')
  if(!useCurrentSender)initSenderInfo(order)
  const verified=requiresAnousithTracking(order.deliveryCourier)&&order.carrierRegistryVerified===true&&order.carrierSyncState==='synced'&&validCarrierTracking(order.deliveryTracking)
  const evidence=orderReceiptEvidence(order,supportsAutomaticShipping(order.deliveryCourier))
  const cod=order.isCod===true&&order.paymentStatus==='unpaid'&&!evidence.settled
    ? evidence.cod===null?'ກວດຍອດ COD / Verify COD':formatMoney(evidence.cod,order.currency)
    : order.paymentStatus==='paid'||evidence.settled||order.isCod===false?'0 / Non-COD':'—'
  return {code:verified?order.deliveryTracking!:order.orderNumber,codeKind:verified?'carrier':'order',carrier:order.deliveryCourier||'—',recipient:order.customerName||'',phone:order.customerPhone||'',destination:order.carrierCurrentBranch?compactAddress(order.carrierCurrentBranch,order.carrierCurrentBranchAddress):compactAddress(order.branchName,order.customerAddress),sender:senderShopName.value,senderPhone:senderShopPhone.value,origin:compactAddress(order.shippingOriginBranchName,senderShopAddress.value),contents:order.shipmentDraft?.parcelName||'',packingItems:labelPackingItems(order.items),cod,serviceFee:evidence.carrierQuote==null?undefined:formatMoney(evidence.carrierQuote,'LAK'),feeNote:evidence.carrierQuote==null?undefined:l({lo:'ອ້າງອີງ',th:'ประมาณการ',en:'Estimate'}),estimatedTotal:evidence.amountAtDestinationEstimate==null?undefined:formatMoney(evidence.amountAtDestinationEstimate,'LAK'),reference:verified?undefined:order.orderNumber}
}
function printLabels(labels: ParcelLabel[], paper:'thermal'|'a4'='thermal') {
  try { if(openParcelLabels(labels,paper))return } catch {}
  noticeType.value='error'
  notice.value=l({lo:'ເປີດໜ້າພິມບໍ່ໄດ້. ກວດ Tracking ແລ້ວລອງໃໝ່.',th:'เปิดหน้าพิมพ์ไม่ได้ ตรวจ Tracking แล้วลองใหม่',en:'Unable to open print preview. Check tracking and retry.'})
}
function openWaybill(order: Order) {
  if(order.origin==='pos'){void openReceipt(order).then(opened=>{if(opened)void printSalesReceipt()});return}
  if(!printableOrder(order))return
  if(requiresAnousithTracking(order.deliveryCourier)){printLabels([orderLabel(order)]);return}
  waybillOrder.value=order
  initSenderInfo(order)
  waybillDialog.value=true
}
function triggerPrint() {
  if(waybillOrder.value&&printableOrder(waybillOrder.value)){const label=orderLabel(waybillOrder.value,true);waybillDialog.value=false;printLabels([label])}
}
const labelSelection=ref<string[]>([])
const printSelecting=ref(false)
watch(()=>activeAccount.value?.id,()=>{labelSelection.value=[];printSelecting.value=false;waybillDialog.value=false;waybillOrder.value=null;closeParcelLabels()})
onBeforeUnmount(closeParcelLabels)

// Status Update Modal
const statusDialog = ref(false)
const updatingStatus = ref(false)
const statusForm = reactive<{
  orderId: string
  paymentStatus: 'unpaid' | 'paid' | 'refunded'
  fulfillmentStatus: 'pending' | 'confirmed' | 'shipping' | 'delivered' | 'returned' | 'cancelled'
  deliveryCourier: string
  deliveryTracking: string
  notes: string
}>({
  orderId: '',
  paymentStatus: 'paid',
  fulfillmentStatus: 'pending',
  deliveryCourier: '',
  deliveryTracking: '',
  notes: '',
})

// Couriers List
const couriers = shippingChoices

const paymentMethods = [
  { value: 'Bank Transfer', label: 'ໂອນຜ່ານທະນາຄານ (Bank Transfer)' },
  { value: 'COD', label: 'ເກັບເງິນປາຍທາງ (Cash on Delivery)' },
  { value: 'Cash', label: 'ເງິນສົດ (Cash)' },
  { value: 'PromptPay', label: 'PromptPay (THB)' },
  { value: 'Other', label: 'ອື່ນໆ' },
]

// Calculated totals for order form
const formSubtotal = computed(() => {
  return orderForm.items.reduce((sum, item) => sum + item.quantity * item.unitPrice, 0)
})

const formTotal = computed(() => {
  const total = formSubtotal.value + Number(orderForm.shippingFee || 0) - Number(orderForm.discount || 0)
  return Math.max(0, total)
})

watch(()=>orderForm.deliveryCourier,courier=>{
 if(courier==='Store Pickup'){orderForm.shippingFee=0;orderForm.deliveryTracking='';if(orderForm.paymentMethod==='COD')orderForm.paymentMethod='Cash'}
 else if(orderForm.paymentMethod==='Cash'&&orderForm.paymentStatus==='unpaid')orderForm.paymentMethod='COD'
})
watch(() => orderForm.paymentMethod, (method) => {
  orderForm.paymentStatus = 'unpaid'
  orderForm.prepaidAmount = 0
})

// Metrics
const route=useRoute()
watch(()=>[route.query.report,route.query.from,route.query.through,route.query.currency,route.query.channel,route.query.warehouse,route.query.work,route.query.before,route.query.followup,route.query.registry],(_,prior)=>{
 const work=['packing','packed','handedOff','overdue','all'].includes(String(route.query.work||''))
 const wasScoped=!!prior&&(prior[0]==='1'||['packing','packed','handedOff','overdue','all'].includes(String(prior[6]||''))||prior[8]==='1'||!!prior[9])
 if(!reportMode.value&&!work&&!wasScoped&&route.query.followup!=='1'&&!registryFilter.value)return
 activeTab.value=reportMode.value||registryFilter.value?'all':work?String(route.query.work):route.query.followup==='1'?'followup':'packing'
 dispatchFilter.value=reportMode.value||registryFilter.value||work||route.query.followup==='1'?'':businessDateKey();searchQuery.value='';selectedWarehouseFilter.value='all';orderPaymentFilter.value='all';orderChannelFilter.value='all';orderPageFilter.value='all';orderCarrierFilter.value='all';orderOriginFilter.value='all';advancedFilters.value=false
},{immediate:true})
watch(()=>route.query.origin,value=>{orderOriginFilter.value=typeof value==='string'&&['manual','pos','live_chat','customer_checkout','carrier_import','unknown'].includes(value)?value:'all'},{immediate:true})
watch(()=>route.query.carrier,value=>{orderCarrierFilter.value=typeof value==='string'&&(['manual','none',...shippingChoices.map(x=>x.value)].includes(value)||orders.value.some(o=>o.deliveryCourier===value))?value:'all'},{immediate:true})
const carrierOptions=computed(()=>[
 {value:'all',title:l({lo:'ທຸກຂົນສົ່ງ',th:'ขนส่งทั้งหมด',en:'All carriers'})},
 {value:'none',title:l({lo:'ຍັງບໍ່ເລືອກຂົນສົ່ງ',th:'ยังไม่เลือกขนส่ง',en:'No carrier selected'})},
 {value:'manual',title:l({lo:'ຂົນສົ່ງອື່ນ (Manual)',th:'ขนส่งอื่น (Manual)',en:'Other carriers (manual)'})},
 ...[...new Set([...shippingChoices.map(x=>x.value),...orders.value.map(x=>x.deliveryCourier||'').filter(Boolean)])].map(value=>({value,title:value==='Store Pickup'?l({lo:'ຮັບເອງທີ່ຮ້ານ',th:'รับเองที่ร้าน',en:'Store pickup'}):value+(supportsAutomaticShipping(value)?' · Sync':' · Manual')}))
])
const carrierMatches=(o:Order)=>orderCarrierFilter.value==='all'||orderCarrierFilter.value==='none'&&!o.deliveryCourier||orderCarrierFilter.value==='manual'&&!!o.deliveryCourier&&o.deliveryCourier!=='Store Pickup'&&!supportsAutomaticShipping(o.deliveryCourier)||orderCarrierFilter.value===o.deliveryCourier
function verifiedAnousithNumber(o:Order){
 return supportsAutomaticShipping(o.deliveryCourier)&&o.carrierRegistryVerified===true&&o.carrierSyncState==='synced'&&validCarrierTracking(o.deliveryTracking)?o.deliveryTracking:''
}
function orderBillDescription(o:Order){
 if(o.carrierRegistryVerified===false)return l({lo:'ກວດສອບ Sync ບິນຂົນສົ່ງ',th:'ตรวจสอบซิงก์บิลขนส่ง',en:'Verify carrier registry'})
 if(o.deliveryCourier==='Store Pickup')return l({lo:'ຮັບເອງ · ບໍ່ມີບິນຂົນສົ່ງ',th:'รับเอง · ไม่มีบิลขนส่ง',en:'Store pickup · no carrier bill'})
 if(!o.deliveryCourier)return l({lo:'ຍັງບໍ່ເລືອກຂົນສົ່ງ',th:'ยังไม่เลือกขนส่ง',en:'No carrier selected'})
 if(!supportsAutomaticShipping(o.deliveryCourier))return o.deliveryCourier+' · Manual'
 if(o.origin==='carrier_import')return o.deliveryCourier+' · '+l({lo:'ນຳເຂົ້າບິນ',th:'นำเข้าบิล',en:'Imported bill'})
 if(o.carrierSubmittedAt&&o.carrierParcelId)return o.deliveryCourier+' · '+l({lo:'ສ້າງບິນຈາກ Packdee',th:'สร้างบิลจาก Packdee',en:'Booked in Packdee'})
 if(o.carrierSyncState==='synced')return o.deliveryCourier+' · '+l({lo:'ບິນເຊື່ອມແລ້ວ',th:'บิลที่เชื่อมแล้ว',en:'Linked carrier bill'})
 return o.deliveryCourier+' · '+l({lo:'ລໍສ້າງຫຼືກວດບິນ',th:'รอสร้างหรือตรวจบิล',en:'Prepare or verify bill'})
}

const {data:carrierStatus,refresh:checkCarrier}=await useApi<{state:string}>('/anousith/session',{
  headers:{'X-Packdee-Workspace':activeAccount.value?.id || ''},retry:0,immediate:can('orders:read')
})
const connection=computed(()=>carrierStatus.value?.state || 'unknown')
const connectionLabel=computed(()=>({
  connected:'Anousith connected', disconnected:'Connect Anousith', reconnect:'Reconnect Anousith',loading:'Anousith Express'
} as Record<string,string>)[connection.value] || 'Check Anousith connection')
const statuses=['all','confirmed','pending','shipping','delivered','returned','cancelled','cod','awaitingCOD','prepaid','paid','unpaid','refunded','prepare','drafts','checkingBill','billCreated'] as const
const workflowLabels={toProcess:{lo:'ລໍຈັດການ',th:'รอจัดการ',en:'To process'},awaitCarrier:{lo:'ລໍບິນ / ສາຂາ',th:'รอบิล / สาขา',en:'Awaiting bill / branch'},carrierActive:{lo:'ຢູ່ກັບຂົນສົ່ງ',th:'อยู่กับขนส่ง',en:'With carrier'},exceptions:{lo:'ຕີກັບ / ຍົກເລີກ',th:'ตีกลับ / ยกเลิก',en:'Returns / cancelled'}}
const statusNames=computed<Record<string,string>>(()=>{
  const labels=locale.value==='lo'
    ? ['ທຸກອໍເດີ','ຢືນຢັນແລ້ວ','ລໍຖ້າ','ຢູ່ກັບຂົນສົ່ງ','ສົ່ງແລ້ວ','ຕີກັບ','ຍົກເລີກ','COD','ລໍຖ້າເງິນ COD','ຈ່າຍລ່ວງໜ້າ','ຈ່າຍແລ້ວ','ຍັງບໍ່ຈ່າຍ','ຄືນເງິນ']
    : locale.value==='th'
    ? ['ทุกออเดอร์','ยืนยันแล้ว','รอดำเนินการ','อยู่กับขนส่ง','ส่งแล้ว','ตีกลับ','ยกเลิก','COD','รอเงิน COD','จ่ายล่วงหน้า','จ่ายแล้ว','ยังไม่จ่าย','คืนเงิน']
    : ['All orders','Confirmed','Pending','With carrier','Delivered','Returned','Cancelled','COD','COD to settle','Prepaid','Paid','Unpaid','Refunded']
  labels.push(l({lo:'ລໍຖ້າຝາກ',th:'รอเตรียมส่ง',en:'To prepare'}),l({lo:'ຮ່າງໃບຝາກ',th:'ร่างใบส่ง',en:'Drafts'}),l({lo:'ລໍກວດການສ້າງບິນ',th:'รอตรวจการสร้างบิล',en:'Bill needs verification'}),l({lo:'ສ້າງບິນແລ້ວ · ລໍ Tracking',th:'สร้างบิลแล้ว · รอ Tracking',en:'Bill created · awaiting tracking'}))
  return {...Object.fromEntries(Object.entries(packingLabels).map(([key,value])=>[key,l(value)])),...Object.fromEntries(Object.entries(workflowLabels).map(([key,value])=>[key,l(value)])),...Object.fromEntries(statuses.map((key,i)=>[key,labels[i] || key])),...Object.fromEntries(Object.entries(carrierStatusLabels).map(([key,value])=>['carrier:'+key,l(value)]))}
})
const paymentKeys=['all','cod','awaitingCOD','prepaid','paid','unpaid','refunded']
const paymentOptions=computed(()=>paymentKeys.map(value=>({value,title:value==='all'?l({lo:'ທຸກການຊຳລະ',th:'การชำระทั้งหมด',en:'All payments'}):statusNames.value[value]||value})))
const statusOptions=computed(()=>['overdue',...statuses.filter(value=>value==='all'||!paymentKeys.includes(value)),...Object.keys(workflowLabels),...Object.keys(carrierStatusLabels).filter(key=>!['LOCKED','COMPLETION_REVIEW'].includes(key)).map(key=>'carrier:'+key)].map(value=>({value,title:value==='overdue'?l({lo:'ເປີດເກີນ 3 ມື້',th:'เปิดเกิน 3 วัน',en:'Open over 3 days'}):statusNames.value[value] || value})))
const locations=computed(()=>[{value:'all',title:l({lo:'ທຸກສາງ',th:'ทุกคลัง',en:'All locations'})},...warehouses.value.map(w=>({value:w.id,title:w.name}))])
const filtered=computed(()=>reportMode.value||!!searchQuery.value || (!lanes.includes(activeTab.value as typeof lanes[number])&&activeTab.value!=='all') || selectedWarehouseFilter.value!=='all'||orderPaymentFilter.value!=='all' || orderChannelFilter.value!=='all'||orderPageFilter.value!=='all'||orderCarrierFilter.value!=='all'||orderOriginFilter.value!=='all')
function settled(o:Order){return o.codTransferStatus==='settled'||o.codTransferStatus==='transferred'}
function payment(o:Order){
  if(o.paymentStatus==='refunded')return statusNames.value.refunded
  if(o.isCod)return settled(o)?l({lo:'ຮັບເງິນ COD ແລ້ວ',th:'รับเงิน COD แล้ว',en:'COD settled'}):o.fulfillmentStatus==='delivered'?statusNames.value.awaitingCOD:'COD'
  return statusNames.value[o.paymentStatus]||o.paymentStatus
}
let openedReceiptId=''
const receiptScope=()=>activeAccount.value?.id&&user.value?.id!=null?activeAccount.value.id+':'+user.value.id:''
watch([()=>route.query.order,orders],([id,list])=>{
  if(typeof id!=='string'){if(openedReceiptId){openedReceiptId='';receiptDialog.value=false}return}
  const row=list.find(o=>o.id===id)
  if(row&&openedReceiptId!==id){openedReceiptId=id;showReceipt(row)}
  else if(!row&&openedReceiptId){openedReceiptId='';receiptDialog.value=false}
},{immediate:true})
watch(receiptDialog,open=>{
 if(!open&&openedReceiptId&&route.query.order===openedReceiptId){
  const id=openedReceiptId;openedReceiptId=''
  const state=billRouter.options.history.state
  // User closes a receipt opened in this list: consume its own history entry.
  // Deep-linked receipts have no trusted list entry; replace only the order query.
  if(detailHistoryBack(state.packdeeReceiptDetail,state.back,receiptScope(),id,billRouter.currentRoute.value.fullPath)){billRouter.back();return}
  const q={...route.query};delete q.order
  void billRouter.replace({path:route.path,query:q})
 }
})

const lanes=['packing','packed','handedOff'] as const
const packingCounts=computed(()=>Object.fromEntries(lanes.map(lane=>[lane,orders.value.filter(o=>matchesOrderView(o,lane)).length])))
function orderWorkflow(o:Order){
 const raw=carrierStatusKey(o)
 if(o.carrierRegistryState==='review')return 'exceptions'
 if(['returned','cancelled'].includes(o.fulfillmentStatus)||raw.includes('BACKWARD')||raw==='TRANSIT_TO_ORIGIN_BRANCH'||raw==='RETURN_COMPLETED')return 'exceptions'
 if(o.fulfillmentStatus==='delivered')return 'delivered'
 if(raw==='REQUESTED'||supportsAutomaticShipping(o.deliveryCourier)&&o.carrierSyncState==='synced'&&!raw||['submitting','ambiguous','accepted'].includes(o.carrierSyncState||''))return 'awaitCarrier'
 if(o.fulfillmentStatus==='shipping'||['ORIGIN_BRANCH_RECEIVED_FORWARD','TRANSIT_TO_DEST_BRANCH','DEST_BRANCH_RECEIVED_FORWARD'].includes(raw))return 'carrierActive'
 return 'toProcess'
}

function packingDisplay(o:Order){
 const lane=packingLane(o)
 if(lane==='handedOff'&&o.deliveryCourier==='Store Pickup')return l({lo:'ຮັບເອງແລ້ວ',th:'รับเองแล้ว',en:'Picked up'})
 if(lane==='handedOff'&&o.deliveryCourier==='Own Delivery')return l({lo:'ຮ້ານສົ່ງມອບແລ້ວ',th:'ร้านส่งมอบแล้ว',en:'Shop handed over'})
 return lane?l(packingLabels[lane]):visibleFulfillment(o)
}
function visibleFulfillment(o:Order){
 if(carrierStatusKey(o)==='COMPLETION_REVIEW')return l(carrierStatusLabels.COMPLETION_REVIEW!)
 if(o.carrierRegistryState==='review')return l({lo:'ກວດສອບ Sync',th:'ตรวจสอบซิงก์',en:'Verify carrier sync'})
 if(o.fulfillmentStatus==='cancelled')return statusNames.value.cancelled
 if(o.fulfillmentStatus==='delivered'){
  if(o.origin==='pos')return l({lo:'ມອບສິນຄ້າແລ້ວ',th:'ส่งมอบสินค้าแล้ว',en:'Counter sale fulfilled'})
  if(o.deliveryCourier==='Store Pickup')return l({lo:'ຮັບເອງແລ້ວ',th:'รับเองแล้ว',en:'Picked up'})
  if(o.deliveryCourier==='Own Delivery')return l({lo:'ຮ້ານສົ່ງມອບແລ້ວ',th:'ร้านส่งมอบแล้ว',en:'Shop handed over'})
 }
 const code=carrierStatusKey(o)
 if(code)return statusNames.value['carrier:'+code]||code
 if(supportsAutomaticShipping(o.deliveryCourier)){
  if(['submitting','ambiguous'].includes(o.carrierSyncState||''))return statusNames.value.checkingBill
  if(o.carrierSyncState==='accepted')return statusNames.value.billCreated
  if(o.carrierSyncState==='synced')return l({lo:'ລໍຖ້າສະຖານະ Anousith',th:'รอสถานะอานุสิทธิ์',en:'Awaiting carrier status'})
  if(canPrepare(o))return statusNames.value[o.shipmentDraft?'drafts':'prepare']
 }
 return statusNames.value[o.fulfillmentStatus]||o.fulfillmentStatus
}
const providerLocked=computed(()=>!!shipmentOrder.value&&supportsAutomaticShipping(shipmentOrder.value.deliveryCourier)&&(!!shipmentOrder.value.carrierSyncState||!!shipmentOrder.value.deliveryTracking))
const canPrepare=(o:Order)=>!o.carrierSyncState && !o.deliveryTracking && supportsAutomaticShipping(o.deliveryCourier) && ['confirmed','pending'].includes(o.fulfillmentStatus)
const needsCOD=(o:Order)=>(!supportsAutomaticShipping(o.deliveryCourier)||o.carrierRegistryState==='delivered') && o.isCod && !settled(o) && o.fulfillmentStatus==='delivered' && o.paymentStatus!=='refunded'
const preparing=ref<Order>()
const editMode=ref<'tracking'|'payment'>('tracking')
const prepareLabel=computed(()=>l({lo:'ກຽມຝາກ',th:'เตรียมส่ง',en:'Prepare'}))
function prepare(o:Order){
 if(!can('pages:connect')||!canPrepare(o))return
 receiptDialog.value=false
 preparing.value=o
}
const carrierStateLabel=(o:Order)=>o.carrierSyncState==='synced'?l({lo:'Sync ບິນສຳເລັດ (ບໍ່ແມ່ນສົ່ງແລ້ວ)',th:'ซิงค์บิลสำเร็จ (ไม่ใช่ส่งแล้ว)',en:'Bill synced (not delivery confirmation)'}):o.carrierSyncState==='accepted'?l({lo:'ສ້າງແລ້ວ · ລໍ Tracking',th:'สร้างแล้ว · รอเลขพัสดุ',en:'Created · awaiting tracking'}):l({lo:'ກວດກັບ Anousith · ຫ້າມສ້າງຊ້ຳ',th:'ตรวจสอบกับ Anousith · ห้ามสร้างซ้ำ',en:'Check carrier · do not resubmit'})
const carrierChecking=ref<string>()
async function reconcileCarrier(o:Order){
 const workspace=activeAccount.value?.id
 if(!workspace||carrierChecking.value||o.carrierSyncState!=='accepted')return
 carrierChecking.value=o.id
 try{
  const result=await $fetch<{state:string;parcelId?:string;trackingId?:string}>('/api/shipping/'+o.id,{method:'POST',retry:0,credentials:'same-origin',headers:{'X-Packdee-Workspace':workspace},body:{workspace,confirm:true,checkOnly:true}})
  if(workspace===activeAccount.value?.id)await savedDraft(result)
 }catch{noticeType.value='error';notice.value=l({lo:'ກວດ Tracking ບໍ່ສຳເລັດ.',th:'ตรวจเลขพัสดุไม่สำเร็จ',en:'Tracking check failed.'})}
 finally{carrierChecking.value=undefined}
}
async function savedDraft(result?:{state:string;parcelId?:string;trackingId?:string}){
 preparing.value=undefined
 noticeType.value='success'
 notice.value=result?carrierStateLabel({carrierSyncState:result.state} as Order):l({lo:'ບັນທຶກຮ່າງແລ້ວ · ຍັງບໍ່ໄດ້ Sync',th:'บันทึกร่างแล้ว · ยังไม่ได้ Sync',en:'Draft saved. Not synced yet.'})
 if(result){activeTab.value='packing';if(['ambiguous','submitting'].includes(result.state))noticeType.value='error'}
 await Promise.all([refresh(),refreshWarehouses()])
}
watch(()=>activeAccount.value?.id,()=>{preparing.value=undefined;statusDialog.value=false;receiptDialog.value=false;createDialog.value=false})
// Filtered Orders
const productImageById=computed(()=>new Map(products.value.map(p=>[p.id,p.imageUrl])))
const packingItemImage=(item:OrderItem)=>item.productImage||productImageById.value.get(item.productId)||''
const packingPrintCandidate=(o:Order)=>!!o.orderNumber&&packingLane(o)!==null&&o.origin!=='pos'&&!!o.deliveryCourier&&o.deliveryCourier!=='Store Pickup'
const packingPrintableOrder=(o:Order)=>packingPrintCandidate(o)&&printableOrder(o)
const blockedAnousithLabels=computed(()=>filteredOrders.value.filter(o=>packingPrintCandidate(o)&&requiresAnousithTracking(o.deliveryCourier)&&!verifiedAnousithNumber(o)).length)
const printEligible=computed(()=>filteredOrders.value.filter(packingPrintableOrder))
const selectedPrintOrders=computed(()=>printEligible.value.filter(o=>labelSelection.value.includes(o.id)))
function cancelPrintMode(){labelSelection.value=[];printSelecting.value=false}
watch([billView,searchQuery,activeTab,dispatchFilter,reportScope,selectedWarehouseFilter,orderPaymentFilter,orderChannelFilter,orderPageFilter,orderCarrierFilter,orderOriginFilter],cancelPrintMode)
function selectPrintOrders(){if(printSelecting.value)labelSelection.value=printEligible.value.slice(0,100).map(o=>o.id)}
function printSelectedOrders(){if(printSelecting.value&&selectedPrintOrders.value.length&&!pending.value)printLabels(selectedPrintOrders.value.map(o=>orderLabel(o)))}
const followupCount=computed(()=>orders.value.filter(o=>!!o.carrierFollowup).length)
const followupFilterLabel=computed(()=>l({lo:'ຕິດຕາມ COD',th:'ติดตาม COD',en:'COD follow-up'}))
function followupLabel(o:Order){
 const f=o.carrierFollowup
 if(!f)return ''
 if(f.kind==='needs_review')return l({lo:'ກວດສອບຂໍ້ມູນຂົນສົ່ງ',th:'ตรวจสอบข้อมูลขนส่ง',en:'Verify carrier data'})
 if(f.kind==='awaiting_branch')return l({lo:'ລໍສາຂາຮັບ '+f.days+' ມື້',th:'รอสาขารับ '+f.days+' วัน',en:'Awaiting branch · '+f.days+' days'})
 if(f.kind==='returning')return l({lo:'ກຳລັງຕີກັບ · ກວດສອບ',th:'กำลังตีกลับ · ตรวจสอบ',en:'Returning · review'})
 return f.basis==='destination_pickup'?l({lo:'ລໍຮັບ '+f.days+' ມື້',th:'รอรับ '+f.days+' วัน',en:'Awaiting pickup '+f.days+' days'}):l({lo:'ຂົນສົ່ງຄ້າງ '+f.days+' ມື້',th:'ขนส่งค้าง '+f.days+' วัน',en:'Transit pending '+f.days+' days'})
}
function canCopyFollowup(o:Order){
 const latest=o.carrierTrackingCheckedAt?Date.parse(o.carrierTrackingCheckedAt):NaN
 return !!verifiedAnousithNumber(o)&&!!o.carrierFollowup&&(carrierStatusKey(o)!=='DEST_BRANCH_RECEIVED_FORWARD'||o.carrierFollowup.basis==='destination_pickup')&&['urgent3','urgent5','urgent7','returning'].includes(o.carrierFollowup.kind)&&Number.isFinite(latest)&&Date.now()-latest>=0&&Date.now()-latest<86400000
}
async function copyFollowup(o:Order){
 const tracking=verifiedAnousithNumber(o)
 if(!tracking||!o.carrierFollowup||!canCopyFollowup(o))return
 const latest=o.carrierTrackingCheckedAt?Date.parse(o.carrierTrackingCheckedAt):NaN
 const fresh=Number.isFinite(latest)&&Date.now()-latest>=0&&Date.now()-latest<86400000
 const atDestination=fresh&&carrierStatusKey(o)==='DEST_BRANCH_RECEIVED_FORWARD'&&o.carrierFollowup.basis==='destination_pickup'
 const pickupDays=o.carrierFollowup.days
 const returning=fresh&&o.carrierFollowup.kind==='returning'
 const message=returning
  ?l({lo:'ພັດສະດຸເລກ '+tracking+' ກຳລັງຕີກັບ. ກະລຸນາຕິດຕໍ່ຮ້ານເພື່ອກວດສອບ.',th:'พัสดุ '+tracking+' กำลังตีกลับ กรุณาติดต่อร้านเพื่อตรวจสอบ',en:'Parcel '+tracking+' is returning. Please contact the shop to review.'})
  :atDestination
  ?l({lo:'ພັດສະດຸເລກ '+tracking+' ຮອດສາຂາປາຍທາງ '+pickupDays+' ມື້ແລ້ວ. ຂົນສົ່ງແຈ້ງໃຫ້ຮັບພາຍໃນ 7 ມື້ຫຼັງຮອດ. ກະລຸນາຕິດຕໍ່ສາຂາ ຫຼື ຮ້ານ.',th:'พัสดุ '+tracking+' ถึงสาขาปลายทาง '+pickupDays+' วันแล้ว ขนส่งแจ้งให้รับภายใน 7 วันหลังถึง กรุณาติดต่อสาขาหรือร้าน',en:'Parcel '+tracking+' arrived at the destination branch '+pickupDays+' days ago. The carrier asks for pickup within 7 days of arrival. Please contact the branch or shop.'})
  :l({lo:'ພັດສະດຸເລກ '+tracking+' ຍັງຢູ່ໃນການຈັດສົ່ງ. ຮ້ານກຳລັງຕິດຕາມໃຫ້.',th:'พัสดุ '+tracking+' ยังอยู่ระหว่างจัดส่ง ร้านกำลังติดตามให้',en:'Parcel '+tracking+' is still in the delivery process. We are following up.'})
 try{await navigator.clipboard.writeText(message+' '+(o.carrierBillUrl||''));noticeType.value='success';notice.value=l({lo:'ສຳເນົາແລ້ວ',th:'คัดลอกแล้ว',en:'Copied'})}
 catch{noticeType.value='error';notice.value=l({lo:'ສຳເນົາບໍ່ສຳເລັດ',th:'คัดลอกไม่สำเร็จ',en:'Unable to copy'})}
}
let followupTimer:ReturnType<typeof setInterval>|undefined
onMounted(()=>{followupTimer=setInterval(()=>{if(activeTab.value==='followup'&&document.visibilityState==='visible'&&!pending.value&&!selectedOrder.value&&!printSelecting.value)void refresh()},60000)})
onBeforeUnmount(()=>{if(followupTimer)clearInterval(followupTimer)})
watch(()=>route.query.followup,value=>{if(value==='1'){if(billView.value==='bills')billView.value='orders';activeTab.value='followup';searchQuery.value='';selectedWarehouseFilter.value='all';orderCarrierFilter.value='all';orderOriginFilter.value='all';orderChannelFilter.value='all';orderPageFilter.value='all';orderPaymentFilter.value='all'}},{immediate:true})
function matchesOrderView(order:Order,tab:string):boolean {
    if(registryFilter.value&&order.carrierRegistryState!==registryFilter.value)return false
    if(reportMode.value&&(!reportScope.value||!matchesOwnerOrderScope(order,reportScope.value)))return false
    if(tab==='followup'&&!order.carrierFollowup)return false
    if(tab==='overdue'&&(!overdueScope.value||!matchesOpenOrderScope(order,overdueScope.value)))return false
    if(Object.hasOwn(packingLabels,tab)&&(packingLane(order)!==tab||(!searchQuery.value.trim()&&!matchesDispatchDate(order,dispatchFilter.value,businessDateKey()))))return false
    if(orderChannelFilter.value!=='all' && orderChannelKey(order)!==orderChannelFilter.value)return false
    if(!carrierMatches(order)||orderOriginFilter.value!=='all'&&(order.origin||'unknown')!==orderOriginFilter.value)return false
    if(Object.hasOwn(workflowLabels,tab)&&orderWorkflow(order)!==tab)return false
    if(orderPageFilter.value!=='all'&&order.pageId!==orderPageFilter.value)return false
    if(tab.startsWith('carrier:')&&carrierStatusKey(order)!==tab.slice(8))return false
    if(tab==='prepare' && (!canPrepare(order)||order.shipmentDraft))return false
    if(tab==='drafts' && (!canPrepare(order)||!order.shipmentDraft))return false
    if(tab==='checkingBill'&&!['submitting','ambiguous'].includes(order.carrierSyncState||''))return false
    if(tab==='billCreated'&&order.carrierSyncState!=='accepted')return false
    if ((tab==='awaitingCOD'||orderPaymentFilter.value==='awaitingCOD') && !needsCOD(order))return false
    if ((tab==='refunded'||orderPaymentFilter.value==='refunded') && order.paymentStatus!=='refunded')return false
    if (['confirmed','pending','returned'].includes(tab) && (order.fulfillmentStatus!==tab||tab==='returned'&&supportsAutomaticShipping(order.deliveryCourier)&&order.carrierRegistryState!=='returning'))return false
    if ((tab === 'prepaid'||orderPaymentFilter.value==='prepaid') && (order.isCod || order.paymentMethod?.toLowerCase().includes('cod'))) return false
    if ((tab === 'cod'||orderPaymentFilter.value==='cod') && (!order.isCod && !order.paymentMethod?.toLowerCase().includes('cod'))) return false
    if ((tab === 'unpaid'||orderPaymentFilter.value==='unpaid') && order.paymentStatus !== 'unpaid') return false
    if ((tab === 'paid'||orderPaymentFilter.value==='paid') && order.paymentStatus !== 'paid') return false
    if (tab === 'shipping' && order.fulfillmentStatus !== 'shipping') return false
    if (tab === 'delivered' && (order.fulfillmentStatus !== 'delivered'||supportsAutomaticShipping(order.deliveryCourier)&&order.carrierRegistryState!=='delivered')) return false
    if (tab === 'cancelled' && order.fulfillmentStatus !== 'cancelled') return false

    // Warehouse filter
    if (selectedWarehouseFilter.value !== 'all' && order.warehouseId !== selectedWarehouseFilter.value) {
      return false
    }

    // Search query
    const q = searchQuery.value.trim().toLowerCase()
    if (!q) return true
    return (
      (order.orderNumber||'').toLowerCase().includes(q) ||
      (order.customerName||'').toLowerCase().includes(q) ||
      (order.customerPhone||'').includes(q) ||
      [order.deliveryCourier,order.branchName,order.shippingOriginBranchName,order.shipmentDraft?.originBranchName,order.shipmentDraft?.recipient,order.shipmentDraft?.phone].join(' ').toLowerCase().includes(q) ||
      !!order.items?.some(item=>[item.productCode,item.productName,item.color,item.size].join(' ').toLowerCase().includes(q)) ||
      !!(order.deliveryTracking && order.deliveryTracking.toLowerCase().includes(q))
    )
}
const filteredOrders = computed(()=>orders.value.filter(order=>matchesOrderView(order,activeTab.value)))

function formatMoney(amount?: number | null, currency = 'LAK') {
  if (amount == null) return '0 ' + currency
  return new Intl.NumberFormat().format(amount) + ' ' + currency
}

function formatDate(iso?: string) { return iso ? formatBusinessDateTime(iso) : '' }

function openCreateOrder() {
  if(!manualRecoveryReady.value||pendingManualOrder.value||creating.value)return
  manualStep.value=1
  orderForm.reservationId="";orderForm.reservationExpiresAt=""
  const defaultWh = warehouses.value.find((w) => w.isDefault) || warehouses.value[0]
  orderForm.warehouseId = defaultWh ? defaultWh.id : ''
  orderForm.pageId = ''
  createRequestKey=crypto.randomUUID()
  orderForm.customerName = ''
  orderForm.customerPhone = ''
  orderForm.customerAddress = ''
  orderForm.shippingFee = 0
  orderForm.discount = 0
  orderForm.currency = 'LAK'
  orderForm.paymentStatus = 'unpaid'
  orderForm.paymentMethod = 'COD'
  orderForm.prepaidAmount = 0
  orderForm.codAmount = 0
  draftBranch.value='';draftCategory.value=''
  orderForm.deliveryCourier = defaultWh?.defaultCourier && (defaultWh.defaultCourier!=='Anousith Express'||connection.value==='connected')?defaultWh.defaultCourier:connection.value==='connected'?'Anousith Express':''
  orderForm.deliveryTracking = ''
  orderForm.notes = ''
  orderForm.items = []
  selectedProductToAdd.value = null
  createDialog.value = true
}

function addProductToForm() {
  if (!selectedProductToAdd.value) return
  const p = selectedProductToAdd.value
  if(orderForm.items.length&&orderForm.currency!==(p.currency||"LAK")){noticeType.value="error";notice.value="Use one currency per order";return}
  if(!orderForm.items.length)orderForm.currency=p.currency||"LAK"
  const c = selectedColorToAdd.value.trim()
  const s = selectedSizeToAdd.value.trim()
  let unitPrice=Number(p.salePrice??0)
  try{const variants=JSON.parse(p.variants||"[]");if(variants.length){const v=variants.find((v:any)=>(v.color||"-")===(c||"-")&&(v.size||"-")===(s||"-"));if(!v||v.disabled||v.quantity<=0){noticeType.value="error";notice.value="Select an available SKU";return};unitPrice=Number(v.price??p.salePrice)}}catch{return}
  if(!(unitPrice>0))return
  const existing = orderForm.items.find(
    (i) => i.productId === p.id && (i.color || '') === (c || '') && (i.size || '') === (s || '')
  )
  if (existing) {
    existing.quantity++
  } else {
    orderForm.items.push({
      productId: p.id,
      productCode: p.code || '',
      productName: p.name,
      productImage: p.imageUrl || '',
      color: c || undefined,
      size: s || undefined,
      quantity: 1,
      unitPrice,
    })
  }
  selectedProductToAdd.value = null
  selectedColorToAdd.value = ''
  selectedSizeToAdd.value = ''
}

function removeFormItem(index: number) {
  orderForm.items.splice(index, 1)
}

const manualStock=useCartStock()
const manualIds=computed(()=>[...new Set(orderForm.items.map(i=>i.productId))].sort())
watch([()=>manualIds.value.join(','),()=>orderForm.warehouseId,createDialog],()=>{if(createDialog.value)void manualStock.refresh(manualIds.value,orderForm.warehouseId)})
async function submitCreateOrder() {
  if(creating.value||!manualRecoveryReady.value||!can('orders:create'))return
  const {workspace,actor}=manualScope.value
  const sameScope=()=>manualScope.value.workspace===workspace&&manualScope.value.actor===actor
  if(!workspace||!actor||pendingManualOrder.value&&(pendingManualOrder.value.workspace!==workspace||pendingManualOrder.value.actor!==actor))return
  const wasPending=!!pendingManualOrder.value
  let request=pendingManualOrder.value
  if(!pendingManualOrder.value){
  if (!orderForm.deliveryCourier) { noticeType.value='error';notice.value=l({lo:'ເລືອກຂົນສົ່ງ ຫຼື ຮັບເອງ',th:'เลือกขนส่งหรือรับเอง',en:'Choose a courier or store pickup.'});return }
  if (!orderForm.customerName.trim() || !validOrderPhone(orderForm.customerPhone,orderForm.deliveryCourier)) {
    noticeType.value = 'error'
    notice.value = l({
      lo: 'ກະລຸນາປ້ອນຊື່ ແລະ ເບີໂທລູກຄ້າ',
      th: 'โปรดกรอกชื่อและเบอร์โทรศัพท์ลูกค้า',
      en: 'Please enter a name and valid customer phone.',
    })
    return
  }
  if (!orderForm.warehouseId) {
    noticeType.value = 'error'
    notice.value = l({
      lo: 'ກະລຸນາເລືອກສາງ ຫຼື ໜ້າຮ້ານ',
      th: 'โปรดเลือกคลังหรือหน้าร้าน',
      en: 'Please select warehouse or shop.',
    })
    return
  }
  if (orderForm.items.length === 0) {
    noticeType.value = 'error'
    notice.value = l({
      lo: 'ກະລຸນາເພີ່ມສິນຄ້າຢ່າງໜ້ອຍ 1 ລາຍການ',
      th: 'โปรดเพิ่มสินค้าอย่างน้อย 1 รายการ',
      en: 'Please add at least 1 product item.',
    })
    return
  }

  }
  creating.value = true
  notice.value = ''
  try {
    if(!pendingManualOrder.value){
    if(orderForm.reservationId){if(Date.parse(orderForm.reservationExpiresAt)<=Date.now()){noticeType.value="error";notice.value=l({lo:"ການຈອງໝົດເວລາ. ກົດແກ້ສິນຄ້າເພື່ອຈອງໃໝ່.",th:"การจองหมดเวลา กลับไปแก้สินค้าเพื่อจองใหม่",en:"Draft expired. Edit items to reserve again."});return}}else{
    await manualStock.refresh(manualIds.value,orderForm.warehouseId)
    if(!sameScope())return
    if(!manualStock.check(orderForm.items)){noticeType.value="error";notice.value="Check stock for each SKU in this warehouse";return}}
    const payload:Record<string,unknown> = {
      requestKey:createRequestKey,confirmed:true,reservationId:orderForm.reservationId||undefined,
      warehouseId: orderForm.warehouseId,
      pageId: undefined,
      customerName: orderForm.customerName.trim(),
      customerPhone: orderForm.customerPhone.trim(),
      customerAddress: orderForm.deliveryCourier==='Store Pickup'?'Store pickup':orderForm.deliveryCourier==='Anousith Express'&&draftBranch.value?'':orderForm.customerAddress.trim(),
      subtotal: formSubtotal.value,
      shippingFee: Number(orderForm.shippingFee || 0),
      discount: Number(orderForm.discount || 0),
      totalAmount: formTotal.value,
      currency: orderForm.currency,
      paymentStatus: orderForm.paymentStatus,
      paymentMethod: orderForm.paymentMethod,
      isCod: orderForm.paymentMethod === 'COD',
      prepaidAmount: orderForm.paymentStatus === 'paid' ? formTotal.value : 0,
      codAmount: orderForm.paymentMethod === 'COD' ? formTotal.value : 0,
      fulfillmentStatus: orderForm.paymentStatus === 'paid' || orderForm.paymentMethod === 'COD' ? 'confirmed' : 'pending',
      branchId:orderForm.deliveryCourier==='Anousith Express'?draftBranch.value:'',
      shippingOriginBranchId:orderForm.deliveryCourier==='Anousith Express'?orderForm.shippingOriginBranchId||'':'',
      rememberOrigin:can('settings:update')&&orderForm.deliveryCourier==='Anousith Express'&&!!orderForm.shippingOriginBranchId&&orderForm.rememberOrigin,
      carrierCategoryId:orderForm.deliveryCourier==='Anousith Express'?draftCategory.value:'',
      deliveryCourier: orderForm.deliveryCourier,
      deliveryTracking: supportsAutomaticShipping(orderForm.deliveryCourier)?'':orderForm.deliveryTracking.trim(),
      notes: orderForm.notes.trim(),
      items: orderForm.items.map((it) => ({
        productId: it.productId,
        productCode: it.productCode,
        productName: it.productName,
        productImage: it.productImage,
        color: it.color || '',
        size: it.size || '',
        quantity: it.quantity,
        unitPrice: it.unitPrice,
      })),
    }

    request={workspace,actor,payload}
    if(!persistManual(request)){noticeType.value='error';notice.value=l({lo:'ເກັບລະຫັດອໍເດີບໍ່ໄດ້. ຍັງບໍ່ສ້າງອໍເດີ.',th:'เก็บรหัสออเดอร์ไม่ได้ ยังไม่ได้สร้าง',en:'Unable to retain order retry key. No order submitted.'});return}
    manualDraft.forget()
    createDialog.value=false
    }
    if(!request||!sameScope())return
    const created = await $fetch<Order>('/api/proxy/api/v1/orders', {
      method:'POST',retry:0,headers:{'X-Packdee-Workspace':workspace},
      body:request.payload,
    })
    if(!created?.id||!created.orderNumber)throw new Error('Incomplete order response')
    clearManual(request)
    if(!sameScope())return
    if(created.warehouse){const wh=warehouses.value.find(w=>w.id===created.warehouseId);if(wh)Object.assign(wh,created.warehouse)}
    orderForm.reservationId="";orderForm.reservationExpiresAt=""
    createDialog.value = false
    noticeType.value = 'success'
    notice.value = l({
      lo: `ສ້າງອໍເດີ #${created.orderNumber} ສຳເລັດແລ້ວ! ຕັດສະຕ໋ອກແລ້ວ`,
      th: `สร้างออเดอร์ #${created.orderNumber} สำเร็จแล้ว! ตัดสต็อกเรียบร้อย`,
      en: `Order #${created.orderNumber} created! Stock deducted.`,
    })
    try{await refresh()}catch{if(sameScope())notice.value=l({lo:'ສ້າງອໍເດີແລ້ວ. ໂຫຼດລາຍການຄືນ.',th:'สร้างออเดอร์แล้ว โหลดรายการใหม่',en:'Order created. Reload the order list.'})}
    try{if(sameScope()&&supportsAutomaticShipping(created.deliveryCourier)&&canPrepare(created))prepare(created)}catch{}
  } catch (err: any) {
    if(!sameScope())return
    const status=err?.statusCode||err?.response?.status
    const code=checkoutErrorCode(err)
    if(request&&clearRejectedManual(status,code,wasPending,!!request.reservationClosed)){
      clearManual(request)
      if(!request.reservationClosed&&request.payload.reservationId){
        try{await $fetch('/api/proxy/api/v1/stock-reservations/'+encodeURIComponent(String(request.payload.reservationId)),{method:'DELETE',retry:0,headers:{'X-Packdee-Workspace':workspace}})}catch{}
      }
      if(!sameScope())return
      orderForm.reservationId="";orderForm.reservationExpiresAt=""
      manualStep.value=1
      createRequestKey=crypto.randomUUID()
      if(request.reservationClosed){noticeType.value='success';notice.value=l({lo:'ກວດແລ້ວ: ບໍ່ມີອໍເດີຈາກລາຍການນີ້. ສ້າງໃໝ່ໄດ້.',th:'ตรวจแล้ว: ไม่มีออเดอร์จากรายการนี้ สร้างใหม่ได้',en:'Verified: this draft did not create an order. You can start a new one.'});return}
      createDialog.value=true
    }
    noticeType.value = 'error'
    notice.value = pendingManualOrder.value?l({lo:'ຜົນບໍ່ທັນຢືນຢັນ. ກົດລອງອໍເດີເດີມອີກຄັ້ງ, ບໍ່ສ້າງຊ້ຳ.',th:'ผลยังไม่ยืนยัน กดลองออเดอร์เดิมอีกครั้ง ไม่สร้างซ้ำ',en:'Result unconfirmed. Retry the same order without duplication.'}):err?.data?.error || err?.message || l({
      lo: 'ສ້າງອໍເດີບໍ່ສຳເລັດ ກະລຸນາກວດສອບສະຕ໋ອກສິນຄ້າ',
      th: 'สร้างออเดอร์ไม่สำเร็จ โปรดตรวจสอบสต็อกสินค้า',
      en: 'Failed to create order. Please check stock.',
    })
  } finally {
    creating.value = false
  }
}

async function openReceipt(order:Order):Promise<boolean>{
 if(billRouter.currentRoute.value.query.order!==order.id){
  const parent=route.fullPath
  const failure=await billRouter.push({path:route.path,query:{...route.query,order:order.id},state:{packdeeReceiptDetail:detailHistoryMarker(receiptScope(),order.id,parent)}})
  if(failure||billRouter.currentRoute.value.query.order!==order.id)return false
 }
 if(openedReceiptId!==order.id){openedReceiptId=order.id;showReceipt(order)}
 await nextTick()
 return receiptDialog.value&&selectedOrder.value?.id===order.id
}
function showReceipt(order: Order) {
  selectedOrder.value = order
  initSenderInfo(order)
  receiptDialog.value = true
  copiedReceipt.value = false
}

async function printSalesReceipt(){
  if(!selectedOrder.value||!import.meta.client||printingReceipt.value)return
  const order=selectedOrder.value,revision=pdfReceiptRevision.value
  clearReceiptPDF()
  printingReceipt.value=true
  await nextTick()
  try{
    const article=document.getElementById('pos-receipt-print')
    if(!article)throw new Error('Receipt unavailable')
    const {makeSalesReceiptPDF}=await import('~/utils/sales-receipt-pdf')
    const bytes=await makeSalesReceiptPDF(article)
    if(pdfReceiptRevision.value!==revision||!receiptDialog.value)return
    receiptPDFUrl.value=URL.createObjectURL(new Blob([new Uint8Array(bytes)],{type:'application/pdf'}))
    receiptPDFFilename.value=order.orderNumber+'.pdf'
  }catch{noticeType.value='error';notice.value=l({lo:'ສ້າງ PDF ບິນບໍ່ສຳເລັດ',th:'สร้าง PDF บิลไม่สำเร็จ',en:'Could not create sales bill PDF'})}
  finally{printingReceipt.value=false}
}

async function copyReceiptText() {
  if (!selectedOrder.value) return
  const o = selectedOrder.value
  const evidence=orderReceiptEvidence(o,supportsAutomaticShipping(o.deliveryCourier))
  const charges=[
    ...(evidence.prepaid!==null && evidence.prepaid>0?['ຍອດຈ່າຍລ່ວງໜ້າ: '+formatMoney(evidence.prepaid,o.currency)]:[]),
    ...(o.isCod?['ຍອດ COD: '+(evidence.cod===null?'—':formatMoney(evidence.cod,o.currency))]:[]),
    ...(evidence.carrierPayer?['ຜູ້ຈ່າຍຄ່າສົ່ງຂອງຂົນສົ່ງ: '+(evidence.carrierPayer==='shop'?'ຮ້ານ':'ຜູ້ຮັບ')]:[]),
    ...(evidence.carrierQuote!==null?['ຄ່າຂົນສົ່ງອ້າງອີງ (ບໍ່ແມ່ນຄ່າຈິງ): '+formatMoney(evidence.carrierQuote,'LAK')]:[]),
    ...(evidence.amountAtDestinationEstimate!==null?['ຍອດຄາດຄະເນທີ່ປາຍທາງ: '+formatMoney(evidence.amountAtDestinationEstimate,'LAK')]:[]),
  ].join('\n')
  const carrierTracking=o.deliveryTracking?(supportsAutomaticShipping(o.deliveryCourier)&&!evidence.trackingVerified?' (Tracking ຍັງບໍ່ທັນຢືນຢັນ)':' (Tracking: '+o.deliveryTracking+')'):''
  const officialBill=evidence.trackingVerified?'\nໃບຝາກ: https://app.anousith.express/landing/search_tracking/bill_share?tacking_number='+encodeURIComponent(o.deliveryTracking!):''
  initSenderInfo(o)
  const itemsText = o.items
    ?.map((i) => {
      const variantStr = [i.color ? `ສີ: ${i.color}` : '', i.size ? `ເບີ: ${i.size}` : ''].filter(Boolean).join(', ')
      return `• ${i.productName}${variantStr ? ` (${variantStr})` : ''} x${i.quantity} = ${formatMoney(i.totalPrice, o.currency)}`
    })
    .join('\n')

  const text = `
==============================
 ໃບບິນຄຳສັ່ງຊື້ / ORDER RECEIPT
 ຮ້ານ: ${senderShopName.value}
${senderShopPhone.value?' ເບີໂທຮ້ານ: '+senderShopPhone.value+'\n':''}${senderShopAddress.value ? ` ທີ່ຢູ່ຮ້ານ: ${senderShopAddress.value}\n` : ''}------------------------------
ເລກທີ: ${o.orderNumber}
ວັນທີ: ${formatDate(o.createdAt)}
------------------------------
 ລູກຄ້າ: ${o.customerName}
 ເບີໂທ: ${o.customerPhone}
 ທີ່ຢູ່: ${o.customerAddress || '—'}
------------------------------
 ລາຍການສິນຄ້າ:
${itemsText}
------------------------------
ລວມຄ່າສິນຄ້າ: ${formatMoney(o.subtotal, o.currency)}
ຄ່າສົ່ງໃນອໍເດີ: ${formatMoney(o.shippingFee, o.currency)}
ສ່ວນຫຼຸດ: ${formatMoney(o.discount, o.currency)}
 ຍອດອໍເດີ: ${formatMoney(o.totalAmount, o.currency)}
${charges?charges+'\n':''}${o.cashReceived!=null?'ຮັບເງິນສົດ: '+formatMoney(o.cashReceived,o.currency)+'\nເງິນທອນ: '+formatMoney(o.changeAmount,o.currency)+'\n':''}------------------------------
 ສະຖານະຊຳລະ: ${payment(o)} (${o.paymentMethod || '—'})
 ຂົນສົ່ງ: ${o.deliveryCourier || '—'}${carrierTracking}${officialBill}
${o.notes ? `ໝາຍເຫດ: ${o.notes}\n` : ''}==============================
ຂອບໃຈທີ່ໃຊ້ບໍລິການ!
`.trim()

  try{await navigator.clipboard.writeText(text)}catch{noticeType.value='error';notice.value=l({lo:'ຄັດລອກບໍ່ໄດ້',th:'คัดลอกไม่สำเร็จ',en:'Unable to copy receipt'});return}
  copiedReceipt.value = true
  setTimeout(() => {
    copiedReceipt.value = false
  }, 2500)
}

const manualOriginName=computed(()=>{const w=warehouses.value.find(w=>w.id===orderForm.warehouseId);return w?.defaultAnousithOriginId===orderForm.shippingOriginBranchId?w?.defaultAnousithOriginName||'':''})
watch([()=>orderForm.warehouseId,createDialog],()=>{if(createDialog.value){orderForm.shippingOriginBranchId=warehouses.value.find(w=>w.id===orderForm.warehouseId)?.defaultAnousithOriginId||'';orderForm.rememberOrigin=false}})
const draftBranch=ref('')
const draftCategory=ref('')
const shipment = reactive({ branch:'',category:'',saved:'', labelUrl:'', actualShipping:'', fees:'', returnFee:'', codTransferStatus:'', link:'' })
const carrierBusy=ref(false)
const carrierNotice=ref('')
async function syncAnousith(){
  const workspace=activeAccount.value?.id
  const id=statusForm.orderId
  const tracking=statusForm.deliveryTracking.trim()
  if (!workspace || !id || !tracking || carrierBusy.value) return
  if(!validCarrierTracking(tracking)){
    carrierNotice.value=l({lo:'ເລກພັດສະດຸ Anousith ຕ້ອງເປັນຕົວເລກ 8–30 ຫຼັກ',th:'เลขพัสดุ Anousith ต้องเป็นตัวเลข 8–30 หลัก',en:'Anousith tracking must be 8–30 digits.'})
    return
  }
  carrierBusy.value=true
  carrierNotice.value=''
  try{
    const result=await $fetch<{status:string;fulfillment:Order['fulfillmentStatus']}>('/api/anousith/tracking/'+encodeURIComponent(id),{
      method:'POST',retry:0,body:{workspace,tracking,branchId:shipment.branch,carrierCategoryId:shipment.category},headers:{'X-Packdee-Workspace':workspace}
    })
    if (id===statusForm.orderId && workspace===activeAccount.value?.id){
      statusForm.fulfillmentStatus=result.fulfillment
      statusForm.deliveryTracking=tracking
      if(shipmentOrder.value?.id===id)shipmentOrder.value={...shipmentOrder.value,deliveryTracking:tracking,carrierSyncState:'synced'}
      carrierNotice.value=(['TRANSIT_TO_ORIGIN_BRANCH','DEST_BRANCH_RECEIVED_BACKWARD'].includes(result.status)?'Return in transit · ':'Saved · ')+result.status
    }
    await refresh()
    if(workspace===activeAccount.value?.id&&shipmentOrder.value?.id===id)shipmentOrder.value=orders.value.find(o=>o.id===id)||shipmentOrder.value
  }catch(e:any){
    const problem=describeAnousithError(e)
    if(e.statusCode===422&&!problem.diagnostic.includes("carrier_direction_unverified"))await checkCarrier()
    carrierNotice.value=(problem.status===404?'No verified bill in the last 30 days.':problem.status===409?'Check the existing shipment and merchant.':l(problem.text))+' · '+problem.diagnostic
  }finally{carrierBusy.value=false}
}
const shipmentOrder=ref<Order>()
const cancelConfirm=ref(false)
const cancelPanel=ref(false)
const cancelBlocked=computed(()=>cancellationBlock(shipmentOrder.value,can('orders:delete')))
const terminalOrder=computed(()=>['cancelled','returned'].includes(shipmentOrder.value?.fulfillmentStatus||''))
const cancelBlockText=computed(()=>{
 const messages={
  terminal:{lo:'ອໍເດີນີ້ສິ້ນສຸດແລ້ວ',th:'ออเดอร์นี้สิ้นสุดแล้ว',en:'This order is closed.'},
  handoff:{lo:'ມອບເຄື່ອງແລ້ວ. ໃຫ້ກວດຮັບເຄື່ອງຄືນ.',th:'ส่งมอบสินค้าแล้ว ให้จัดการรับคืนสินค้า',en:'Already handed over. Record the physical return.'},
  carrier:{lo:'ມີບິນຂົນສົ່ງ. ກວດກັບຂົນສົ່ງກ່ອນ.',th:'มีบิลขนส่งแล้ว ต้องตรวจสอบกับขนส่งก่อน',en:'Carrier bill exists. Reconcile with the carrier first.'},
  cod:{lo:'ມີເງິນ COD ທີ່ບັນທຶກແລ້ວ. ກວດການເງິນກ່ອນ.',th:'มีเงิน COD บันทึกไว้แล้ว ต้องกระทบยอดก่อน',en:'COD money is recorded. Reconcile it first.'},
  permission:{lo:'ບໍ່ມີສິດຍົກເລີກ',th:'ไม่มีสิทธิ์ยกเลิก',en:'Cancellation permission required.'}
 }
 return cancelBlocked.value?l(messages[cancelBlocked.value]):''
})
async function cancelLocalOrder(){
 const order=shipmentOrder.value, workspace=activeAccount.value?.id
 if(!order||!workspace||cancelBlocked.value||!cancelConfirm.value||updatingStatus.value||carrierBusy.value)return
 updatingStatus.value=true
 notice.value=''
 try {
  const saved=await $fetch<Order>('/api/proxy/api/v1/orders/'+encodeURIComponent(order.id)+'/cancel',{method:'PUT',retry:0,body:{},headers:{'X-Packdee-Workspace':workspace}})
  if(activeAccount.value?.id!==workspace)return
  if(saved.fulfillmentStatus!=='cancelled')throw new Error('not confirmed')
  shipmentOrder.value=saved;statusForm.fulfillmentStatus='cancelled';cancelPanel.value=false;cancelConfirm.value=false;statusDialog.value=false
  noticeType.value='success';notice.value=l({lo:'ຍົກເລີກແລ້ວ. ປະຫວັດເງິນບໍ່ປ່ຽນ.',th:'ยกเลิกแล้ว ประวัติเงินยังคงเดิม',en:'Cancelled. Payment history preserved.'})
  try{await refresh()}catch{}
 }catch(err:any){
  if(activeAccount.value?.id!==workspace)return
  const code=err?.data?.data?.code||err?.data?.error?.code||err?.data?.code
  noticeType.value='error'
  notice.value=code==='order_stock_evidence_missing'?l({lo:'ບໍ່ພົບຫຼັກຖານຕັດ Stock. ກວດປະຫວັດສາງກ່ອນ.',th:'ไม่พบหลักฐานตัด Stock เดิม กรุณาตรวจประวัติคลังก่อน',en:'Original stock deduction could not be verified. Review stock history first.'}):l({lo:'ຍັງບໍ່ຢືນຢັນການຍົກເລີກ. ກວດສະຖານະໃໝ່ກ່ອນລອງ.',th:'ยังไม่ยืนยันการยกเลิก ตรวจสถานะล่าสุดก่อนลองอีกครั้ง',en:'Cancellation not confirmed. Refresh the order before retrying.'})
  try{await refresh();const current=orders.value.find(o=>o.id===order.id);if(current){shipmentOrder.value=current; statusForm.fulfillmentStatus=current.fulfillmentStatus;if(current.fulfillmentStatus==='cancelled'){cancelPanel.value=false;cancelConfirm.value=false;noticeType.value='success';notice.value=l({lo:'ຢືນຢັນຍົກເລີກແລ້ວ',th:'ยืนยันการยกเลิกแล้ว',en:'Cancellation confirmed.'})}}}catch{}
 }finally{updatingStatus.value=false}
}
function openStatusModal(order: Order) {
  cancelPanel.value=false;cancelConfirm.value=false
  notice.value=''
  editMode.value=needsCOD(order)?'payment':'tracking'
  shipmentOrder.value=order
  carrierNotice.value=''
  Object.assign(shipment, {branch:order.branchId || '',category:order.carrierCategoryId || '',saved:[order.branchName,order.carrierCategoryTitle].filter(Boolean).join(' · '),labelUrl:order.labelUrl || '', actualShipping:order.actualShipping ?? '', fees:order.fees ?? '', returnFee:Number(order.returnFee)>0?String(order.returnFee):'', codTransferStatus:order.isCod ? order.codTransferStatus || 'pending' : '', link:order.statusToken ? location.origin + '/api/status/' + order.statusToken : ''})
  statusForm.orderId = order.id
  statusForm.paymentStatus = order.paymentStatus
  statusForm.fulfillmentStatus = order.fulfillmentStatus
  statusForm.deliveryCourier = order.deliveryCourier || 'Anousith Express'
  statusForm.deliveryTracking = order.deliveryTracking || ''
  statusForm.notes = order.notes || ''
  statusDialog.value = true
}

async function saveStatusUpdate() {
  if (!statusForm.orderId || cancelPanel.value) return
  if (statusForm.deliveryCourier==='Anousith Express' && statusForm.deliveryTracking.trim() && statusForm.deliveryTracking.trim()!==shipmentOrder.value?.deliveryTracking) {
    carrierNotice.value=l({lo:'ກົດກວດພັດສະດຸກ່ອນບັນທຶກ Tracking',th:'ตรวจสอบเลขพัสดุก่อนบันทึก',en:'Verify the carrier tracking number before saving.'})
    return
  }
  updatingStatus.value = true
  notice.value = ''
  try {
    await $fetch(`/api/proxy/api/v1/orders/${statusForm.orderId}/status`, {
      method: 'PUT',
      body: {
        labelUrl:shipment.labelUrl,
        actualShipping:shipment.actualShipping === '' ? undefined : Number(shipment.actualShipping),
        fees:shipment.fees === '' ? undefined : Number(shipment.fees),
        returnFee:shipment.returnFee === '' ? undefined : Number(shipment.returnFee),
        codTransferStatus:shipment.codTransferStatus || undefined,
        paymentStatus: statusForm.paymentStatus,
        fulfillmentStatus: terminalOrder.value||statusForm.fulfillmentStatus===shipmentOrder.value?.fulfillmentStatus?undefined:statusForm.fulfillmentStatus,
        branchId:statusForm.deliveryCourier==='Anousith Express'?shipment.branch:'',
        carrierCategoryId:statusForm.deliveryCourier==='Anousith Express'?shipment.category:'',
        deliveryCourier: statusForm.deliveryCourier,
        deliveryTracking: statusForm.deliveryCourier==='Anousith Express' && statusForm.deliveryTracking.trim() && statusForm.deliveryTracking.trim()!==shipmentOrder.value?.deliveryTracking ? undefined : statusForm.deliveryTracking.trim(),
        notes: statusForm.notes.trim(),
      },
    })
    statusDialog.value = false
    noticeType.value = 'success'
    notice.value = l({
      lo: 'ອັບເດດສະຖານະອໍເດີສຳເລັດແລ້ວ',
      th: 'อัปเดตสถานะออเดอร์เรียบร้อยแล้ว',
      en: 'Order status updated successfully.',
    })
    await refresh()
  } catch (err: any) {
    noticeType.value = 'error'
    notice.value = err?.data?.error || err?.message || l({
      lo: 'ອັບເດດບໍ່ສຳເລັດ',
      th: 'อัปเดตไม่สำเร็จ',
      en: 'Failed to update order status.',
    })
  } finally {
    updatingStatus.value = false
  }
}
</script>

<template>
  <div class="orders-page" :class="{'bills-view':billView==='bills'}">
    <AppPageHeader :title="posReceiptHistory?l({lo:'ປະຫວັດບິນ POS',th:'ประวัติบิล POS',en:'POS receipts'}):billView==='bills'?l({lo:'ບິນທັງໝົດ',th:'บิลทั้งหมด',en:'All bills'}):l({lo:'ອໍເດີ',th:'ออเดอร์',en:'Orders'})">
        <NuxtLink v-if="posReceiptHistory" to="/pos" class="inline-action"><v-icon icon="mdi-arrow-left" size="20"/> {{l({lo:'ກັບໄປຂາຍ',th:'กลับไปขาย',en:'Back to POS'})}}</NuxtLink>
        <v-btn v-else-if="billView!=='bills'&&can('orders:create')" :disabled="!manualRecoveryReady||!!pendingManualOrder||creating" color="primary" variant="flat" prepend-icon="mdi-plus" @click="openCreateOrder">
          {{ l({ lo: 'ສ້າງອໍເດີໃໝ່', th: 'สร้างออเดอร์ใหม่', en: 'New Order' }) }}
        </v-btn>
      </AppPageHeader>
      <div v-if="!posReceiptHistory" class="order-links">
        <NuxtLink v-if="can('settings:update')" to="/orders/carrier-inbox"><v-icon icon="mdi-package-variant-closed" size="18"/> {{l({lo:'ບິນຂົນສົ່ງ',th:'บิลขนส่ง',en:'Carrier bills'})}}</NuxtLink>
        <NuxtLink to="/orders/returns"><v-icon icon="mdi-package-variant" size="18"/> {{l({lo:'ຮັບສິນຄ້າຄືນ',th:'รับสินค้าคืน',en:'Returns'})}}</NuxtLink>
        <NuxtLink v-if="can('settings:update')&&(billView!=='bills'||connection!=='connected')" data-testid="carrier-connection" :to="{path:'/settings/shipping',query:{from:'orders'}}" :class="{connected:connection==='connected'}">
          <v-icon :icon="connection==='connected'?'mdi-check-circle-outline':'mdi-truck-outline'" size="18"/> {{connectionLabel}}
        </NuxtLink>
        <span v-else-if="billView!=='bills'">{{connection==='connected'?'Anousith connected':'Anousith Express'}}</span>

      </div>


    <v-alert v-if="manualRecoveryError" type="error" variant="tonal" role="alert">{{l({lo:'ອ່ານອໍເດີຄ້າງບໍ່ໄດ້. ກວດປະຫວັດກ່ອນສ້າງໃໝ່.',th:'อ่านออเดอร์ค้างไม่ได้ ตรวจประวัติก่อนสร้างใหม่',en:'Unable to read pending order. Check order history before creating another.'})}} <button class="inline-action" @click="restorePendingManual">{{l({lo:'ໂຫຼດຄືນ',th:'โหลดใหม่',en:'Reload'})}}</button></v-alert>
    <v-alert v-if="pendingManualOrder" type="warning" variant="tonal" class="mb-4" role="alert" data-testid="manual-order-recovery">
      <strong>{{l({lo:'ມີອໍເດີທີ່ຍັງບໍ່ຢືນຢັນ',th:'มีออเดอร์ที่ยังไม่ยืนยัน',en:'Unconfirmed order'})}} · {{pendingManualSummary}}</strong>
      <p>{{l({lo:'ກວດອໍເດີເດີມກ່ອນສ້າງໃໝ່. ຢ່າເກັບເງິນຊ້ຳ.',th:'ตรวจออเดอร์เดิมก่อนสร้างใหม่ อย่าเก็บเงินซ้ำ',en:'Resolve the original order before creating another. Do not collect payment twice.'})}}</p>
      <v-btn size="small" color="primary" :loading="creating" @click="submitCreateOrder">{{l({lo:'ກວດອໍເດີເດີມ',th:'ตรวจออเดอร์เดิม',en:'Retry same order'})}}</v-btn>
      <v-btn v-if="pendingManualOrder.payload.reservationId&&!pendingManualOrder.reservationClosed" size="small" variant="text" :disabled="creating" @click="closePendingReservation">{{l({lo:'ປິດການຈອງ ແລະກວດອໍເດີ',th:'ปิดการจองและตรวจออเดอร์',en:'Close reservation and verify order'})}}</v-btn>
    </v-alert>

    <!-- Alert Notices -->
    <v-alert v-if="notice" :type="noticeType" variant="tonal" closable class="mb-4" @click:close="notice=''">
      {{ notice }}
    </v-alert>
    <v-alert v-if="error" type="error" variant="tonal" class="mb-4">
      {{ l({ lo: 'ໂຫຼດຂໍ້ມູນອໍເດີບໍ່ສຳເລັດ', th: 'โหลดข้อมูลออเดอร์ไม่สำเร็จ', en: 'Orders could not be loaded.' }) }}
      <button class="inline-action" @click="refresh()">{{ l({ lo: 'ລອງໃໝ່', th: 'ลองอีกครั้ง', en: 'Try again' }) }}</button>
    </v-alert>

    <AppWorkflowTabs v-if="!posReceiptHistory" v-model="billView" :items="billViews" :label="l({lo:'ຈັດການບິນ',th:'จัดการบิล',en:'Manage bills'})"/>
    <UnifiedBillRegister v-if="billView==='bills'" :key="posReceiptHistory?'pos':'all'" :pos-only="posReceiptHistory" :orders="orders" :order-pending="pending" :order-error="!!error" :order-status="visibleFulfillment" :payment-status="payment" :can-print-order="printableOrder" :order-label="orderLabel" @open-order="openReceipt" @refresh-orders="refresh"/>
    <div v-else>
    <div v-show="!printSelecting" class="order-work-controls">
    <nav class="work-lanes" data-testid="order-queue" aria-label="Order queues">
      <button v-for="lane in lanes" :key="lane" type="button" :aria-pressed="activeTab===lane" @click="activeTab=lane">{{statusNames[lane]}} · {{packingCounts[lane]||0}}</button>
    </nav>
    <button type="button" data-testid="cod-followup-toggle" class="followup-toggle" :aria-pressed="activeTab==='followup'" @click="activeTab=activeTab==='followup'?'handedOff':'followup'"><v-icon icon="mdi-clock-alert-outline" size="19"/> {{followupFilterLabel}} · {{followupCount}}</button>
    <p v-if="activeTab==='followup'" class="followup-hint">{{l({lo:'3/5/7 ມື້: ຂົນສົ່ງນັບຈາກສາຂາຕົ້ນທາງຮັບ; ລໍລູກຮັບນັບຈາກຮອດປາຍທາງ. ຂໍ້ມູນບໍ່ຄົບແຍກລໍກວດ.',th:'3/5/7 วัน: ขนส่งนับจากต้นทางรับ รอลูกค้ารับนับจากถึงปลายทาง ข้อมูลไม่ครบแยกรอตรวจ',en:'3/5/7 days: transit from origin acceptance, pickup from destination arrival. Missing data goes to review.'})}}</p>
    <div v-if="activeTab==='overdue'" class="report-scope" data-testid="owner-overdue-scope"><div><strong>{{l({lo:'ອໍເດີເປີດເກີນ 3 ມື້',th:'ออเดอร์เปิดเกิน 3 วัน',en:'Open orders over 3 days'})}}</strong><small v-if="overdueScope">{{formatBusinessDateTime(new Date(overdueScope.before))}}<template v-if="overdueScope.warehouse"> · {{warehouses.find(w=>w.id===overdueScope?.warehouse)?.name||l({lo:'ສາງທີ່ເລືອກ',th:'คลังที่เลือก',en:'Selected warehouse'})}}</template></small><small v-else role="alert">{{l({lo:'ຊ່ວງລາຍງານບໍ່ຖືກຕ້ອງ',th:'ช่วงรายงานไม่ถูกต้อง',en:'Invalid cutoff'})}}</small></div><button type="button" @click="clearReportScope();activeTab='all'">{{l({lo:'ທຸກອໍເດີ',th:'ทุกออเดอร์',en:'All orders'})}}</button></div>
    <div v-if="registryFilter" class="report-scope"><div><strong>{{l({lo:"ບິນຂົນສົ່ງຕາມ Dashboard",th:"บิลขนส่งตามแดชบอร์ด",en:"Carrier dashboard orders"})}}</strong><small>{{l(registryLabels[registryFilter as keyof typeof registryLabels])}}</small></div><button type="button" @click="clearRegistryScope">{{l({lo:"ທຸກອໍເດີ",th:"ทุกออเดอร์",en:"All orders"})}}</button></div>
    <div v-if="reportMode" class="report-scope" data-testid="owner-report-scope">
      <div v-if="reportScope"><strong>{{l({lo:'ອໍເດີຕາມລາຍງານ',th:'ออเดอร์ตามรายงาน',en:'Report orders'})}}</strong><small>{{reportScope.from}} – {{reportScope.through}} · {{reportScope.currency}}<template v-if="reportScope.channel"> · {{reportScope.channel==='unknown'?l({lo:'ອື່ນໆ',th:'อื่นๆ',en:'Other'}):reportScope.channel}}</template><template v-if="reportScope.warehouse"> · {{warehouses.find(w=>w.id===reportScope?.warehouse)?.name||l({lo:'ສາງທີ່ເລືອກ',th:'คลังที่เลือก',en:'Selected warehouse'})}}</template></small></div>
      <strong v-else role="alert">{{l({lo:'ຊ່ວງລາຍງານບໍ່ຖືກຕ້ອງ',th:'ช่วงรายงานไม่ถูกต้อง',en:'Invalid report period'})}}</strong>
      <button type="button" @click="clearReportScope">{{l({lo:'ລ້າງຊ່ວງລາຍງານ',th:'ล้างช่วงรายงาน',en:'Clear report scope'})}}</button>
    </div>
    <div v-if="Object.hasOwn(packingLabels,activeTab)&&!reportMode" class="dispatch-filter"><label>{{l({lo:'ວັນສົ່ງ',th:'วันส่ง',en:'Dispatch date'})}} <input type="date" v-model="dispatchFilter" :aria-label="l({lo:'ວັນສົ່ງ',th:'วันส่ง',en:'Dispatch date'})"></label><button type="button" @click="dispatchFilter=businessDateKey()">{{l({lo:'ມື້ນີ້',th:'วันนี้',en:'Today'})}}</button><button type="button" @click="dispatchFilter=''">{{l({lo:'ທຸກວັນ',th:'ทุกวัน',en:'All dates'})}}</button></div>
    <div class="queue-tools compact-order-tools">
      <input type="search" v-model="searchQuery" aria-label="Search orders" :placeholder="l({lo:'ຄົ້ນຫາອໍເດີ ຫຼື ສິນຄ້າ',th:'ค้นหาออเดอร์หรือสินค้า',en:'Search orders or products'})">

      <button type="button" class="order-filter-toggle" :aria-expanded="advancedFilters" aria-controls="order-extra-filters" @click="advancedFilters=!advancedFilters">
        <v-icon icon="mdi-filter-variant" size="20"/><span>{{l({lo:'ກອງ',th:'ตัวกรอง',en:'Filters'})}}</span><strong v-if="extraFilterCount">{{extraFilterCount}}</strong><v-icon :icon="advancedFilters?'mdi-chevron-up':'mdi-chevron-down'" size="18"/>
      </button>
    </div>
    <div id="order-extra-filters" v-show="advancedFilters" class="order-extra-filters">
      <div class="order-source-filters">
      <select v-model="orderCarrierFilter" :aria-label="l({lo:'ຂົນສົ່ງ',th:'ขนส่ง',en:'Carrier'})"><option v-for="option in carrierOptions" :key="option.value" :value="option.value">{{option.title}}</option></select>
      <select v-model="orderChannelFilter" :aria-label="l({lo:'ຊ່ອງທາງ',th:'ช่องทาง',en:'Channel'})"><option value="all">{{l({lo:'ທຸກຊ່ອງທາງ',th:'ทุกช่องทาง',en:'All channels'})}}</option><option value="facebook">Facebook Page</option><option value="whatsapp">WhatsApp</option><option value="instagram">Instagram</option><option value="pos">POS</option><option value="unknown">{{l({lo:'ອື່ນໆ',th:'อื่น ๆ',en:'Other / unknown'})}}</option></select>
      <select v-model="orderPageFilter" :aria-label="l({lo:'Page / ເບີ',th:'เพจ / เบอร์',en:'Page / phone'})"><option value="all">{{l({lo:'ທຸກ Page / ເບີ',th:'ทุกเพจ / เบอร์',en:'All pages / numbers'})}}</option><option v-for="p in orderPageOptions" :key="p.id" :value="p.id">{{p.name}}</option></select>
      <select v-model="orderOriginFilter" :aria-label="l({lo:'ທີ່ມາ Order',th:'ที่มาออเดอร์',en:'Order source'})"><option value="all">{{l({lo:'ທຸກແຫຼ່ງ Order',th:'ทุกแหล่งออเดอร์',en:'All order sources'})}}</option><option value="manual">{{l({lo:'ສ້າງເອງໃນ Packdee',th:'สร้างใน Packdee',en:'Packdee manual'})}}</option><option value="pos">POS</option><option value="live_chat">Live Chat</option><option value="customer_checkout">{{l({lo:'ລູກຄ້າສັ່ງເອງ',th:'ลูกค้าสั่งเอง',en:'Customer checkout'})}}</option><option value="carrier_import">{{l({lo:'ນຳເຂົ້າຈາກບິນຂົນສົ່ງ',th:'นำเข้าจากบิลขนส่ง',en:'Carrier bill import'})}}</option><option value="unknown">{{l({lo:'ບໍ່ຮູ້ທີ່ມາ',th:'ไม่ทราบที่มา',en:'Unknown source'})}}</option></select>
      </div>
      <div class="order-detail-filters">
      <OrderFilter v-model="activeTab" icon="mdi-filter-variant" label="Order status" :items="statusOptions"/>
      <OrderFilter v-model="selectedWarehouseFilter" icon="mdi-warehouse" label="Warehouse" :items="locations"/>
      <OrderFilter v-model="orderPaymentFilter" icon="mdi-cash-multiple" :label="l({lo:'ການຊຳລະ',th:'การชำระ',en:'Payment'})" :items="paymentOptions"/>
      </div>
    </div>
    <div class="queue-count"><span aria-live="polite">{{l({lo:'ພົບ',th:'พบ',en:'Showing'})}} {{ filteredOrders.length }} {{l({lo:'ອໍເດີ',th:'ออเดอร์',en:'orders'})}} <small>· {{l({lo:'ທັງໝົດທີ່ໂຫຼດ',th:'ทั้งหมดที่โหลด',en:'loaded total'})}} {{orders.length}}</small></span>
      <button v-if="filtered" type="button" @click="clearReportScope();searchQuery='';activeTab='packing';dispatchFilter=businessDateKey();selectedWarehouseFilter='all';orderPaymentFilter='all';orderChannelFilter='all';orderPageFilter='all';orderCarrierFilter='all';orderOriginFilter='all'">{{ l({lo:'ລ້າງຕົວກອງ',th:'ล้างตัวกรอง',en:'Clear filters'}) }}</button>
      <button v-if="(printEligible.length||blockedAnousithLabels)&&!printSelecting" type="button" @click="printSelecting=true" :aria-label="l({lo:'ພິມສະຕິກເກີ',th:'พิมพ์สติกเกอร์',en:'Print labels'})"><v-icon icon="mdi-printer-outline" size="18"/> {{l({lo:'ພິມ',th:'พิมพ์',en:'Print'})}}</button><button type="button" @click="refresh();checkCarrier()"><v-icon icon="mdi-refresh" :class="{'mdi-spin':pending}" size="18"/> {{ l({lo:'ໂຫຼດໃໝ່',th:'รีเฟรช',en:'Refresh'}) }}</button>
    </div>
    </div>
    <section v-if="printSelecting" class="print-selection-toolbar" data-testid="packing-print-mode" aria-label="Print labels">
      <div class="print-selection-heading"><strong><v-icon icon="mdi-printer-outline" size="20"/> {{l({lo:'ເລືອກບິນພິມ',th:'เลือกบิลพิมพ์',en:'Select labels to print'})}}</strong><button type="button" class="print-cancel" @click="cancelPrintMode">{{l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'})}}</button></div>
      <p v-if="blockedAnousithLabels" role="status" data-testid="blocked-carrier-labels">{{blockedAnousithLabels}} {{l({lo:'ບິນອານຸສິດຍັງບໍ່ມີ Tracking ທີ່ຢືນຢັນ. ຕ້ອງ Sync ກ່ອນພິມ.',th:'บิลอานุสิทธิ์ยังไม่มีเลขพัสดุที่ยืนยัน ต้อง Sync ก่อนพิมพ์',en:'Anousith labels await verified tracking. Sync before printing.'})}}</p>
      <div class="print-selection-actions"><span aria-live="polite">{{selectedPrintOrders.length}} / {{printEligible.length}}</span><button type="button" :disabled="!printEligible.length||pending" @click="selectPrintOrders">{{printEligible.length>100?l({lo:'ເລືອກ 100 ບິນ',th:'เลือก 100 บิล',en:'Select 100'}):l({lo:'ເລືອກທັງໝົດ',th:'เลือกทั้งหมด',en:'Select all'})}}</button><button type="button" class="print-submit" :disabled="!selectedPrintOrders.length||pending" @click="printSelectedOrders">PDF ({{selectedPrintOrders.length}})</button></div>
    </section>
    <p v-if="pending" role="status" class="queue-empty">{{l({lo:'ກຳລັງໂຫຼດ…',th:'กำลังโหลด…',en:'Loading orders…'})}}</p>
    <p v-else-if="!(printSelecting?printEligible:filteredOrders).length && !error" class="queue-empty">{{ printSelecting?l({lo:'ບໍ່ມີບິນພິມໄດ້ໃນລາຍການນີ້',th:'ไม่มีบิลพิมพ์ได้ในรายการนี้',en:'No printable labels in this list'}):orders.length?l({lo:'ບໍ່ພົບອໍເດີ',th:'ไม่พบออเดอร์',en:'No matching orders'}):l({lo:'ຍັງບໍ່ມີອໍເດີ',th:'ยังไม่มีออเดอร์',en:'No orders yet'}) }}</p>
    <section v-else class="queue packing-queue" :class="{'is-print-selecting':printSelecting}" aria-label="Orders">
      <header class="queue-column-head"><span>{{l({lo:'ສິນຄ້າ & ຈຳນວນ',th:'สินค้าและจำนวน',en:'Products & quantity'})}}</span><span>{{l({lo:'ຂົນສົ່ງ / ປາຍທາງ',th:'ขนส่ง / ปลายทาง',en:'Carrier / destination'})}}</span><span>{{l({lo:'ລູກຄ້າ',th:'ลูกค้า',en:'Customer'})}}</span><span>{{l({lo:'ຍອດ & ຊຳລະ',th:'ยอดและชำระ',en:'Total & payment'})}}</span><span>{{printSelecting?l({lo:'ເລືອກພິມ',th:'เลือกพิมพ์',en:'Select print'}):l({lo:'ຈັດການ',th:'จัดการ',en:'Actions'})}}</span></header>
      <article v-for="order in (printSelecting?printEligible:filteredOrders)" :key="order.id" class="queue-line packing-card" :class="{'is-label-selected':printSelecting&&labelSelection.includes(order.id)}">
        <div class="queue-items">
          <div class="queue-items-head"><span class="queue-stage" :data-state="order.fulfillmentStatus">{{packingDisplay(order)}}</span><span v-if="order.carrierFollowup" class="followup-badge" :data-urgency="order.carrierFollowup.kind">{{followupLabel(order)}}</span><small>{{(order.items||[]).reduce((n,item)=>n+Number(item.quantity||0),0)}} {{l({lo:'ອັນ',th:'ชิ้น',en:'items'})}}</small></div>
          <ul v-if="order.items?.length" class="queue-product-list"><li v-for="(item,i) in order.items" :key="item.id||i"><div class="queue-product-image"><v-img v-if="packingItemImage(item)" :src="packingItemImage(item)" :alt="item.productName" cover width="44" height="44"><template #error><v-icon icon="mdi-package-variant-closed" size="23"/></template></v-img><v-icon v-else icon="mdi-package-variant-closed" size="23" aria-hidden="true"/></div><div class="queue-product-info"><strong>{{item.productName||item.productCode||l({lo:'ສິນຄ້າບໍ່ມີຊື່',th:'สินค้าไม่มีชื่อ',en:'Unnamed product'})}}</strong><div v-if="item.color||item.size||item.productCode" class="queue-variants"><span v-if="item.color">{{item.color}}</span><span v-if="item.size">{{item.size}}</span><small v-if="item.productCode">{{item.productCode}}</small></div></div><b class="queue-product-qty">×{{item.quantity}}</b></li></ul>
          <small v-else>{{l({lo:'ບໍ່ມີລາຍການສິນຄ້າ',th:'ไม่มีรายการสินค้า',en:'No item details'})}}</small>
        </div>
        <div class="queue-shipping">
          <v-icon icon="mdi-truck-outline" size="20" aria-hidden="true"/>
          <div><strong>{{order.deliveryCourier==='Store Pickup'?l({lo:'ຮັບເອງທີ່ຮ້ານ',th:'รับเองที่ร้าน',en:'Store pickup'}):order.deliveryCourier||l({lo:'ຍັງບໍ່ເລືອກຂົນສົ່ງ',th:'ยังไม่เลือกขนส่ง',en:'No carrier selected'})}}</strong><small v-if="order.carrierCurrentBranch||order.branchName">{{order.carrierCurrentBranch||order.branchName}}</small><small v-else-if="order.customerAddress">{{order.customerAddress}}</small>
          <small v-if="!Object.hasOwn(packingLabels,activeTab)&&order.carrierRegistryVerified!==false" class="source-line">{{orderBillDescription(order)}}</small>
          <div v-if="verifiedAnousithNumber(order)" class="queue-carrier-number" data-testid="primary-carrier-number"><v-icon icon="mdi-barcode" size="18"/><span>{{verifiedAnousithNumber(order)}}</span></div>
          <small v-if="order.carrierRegistryState==='review'" class="followup-badge">{{order.carrierRegistryVerified?l({lo:"ກວດສອບສະຖານະ",th:"ตรวจสอบสถานะ",en:"Verify status"}):l({lo:"ບໍ່ມີເລກບິນທີ່ຢືນຢັນ",th:"ไม่มีเลขบิลที่ยืนยัน",en:"No verified carrier number"})}}</small><small v-else-if="verifiedAnousithNumber(order)" data-testid="actual-carrier-status">Anousith · {{visibleFulfillment(order)}}</small>
          <small v-else-if="supportsAutomaticShipping(order.deliveryCourier)" class="queue-carrier-pending" data-testid="unsynced-carrier-number">{{l({lo:'ຍັງບໍ່ມີເລກບິນຂົນສົ່ງ',th:'ยังไม่มีเลขบิลขนส่งที่ยืนยัน',en:'No verified carrier bill number'})}}</small><small v-else-if="order.deliveryTracking">Tracking: {{order.deliveryTracking}}</small>
          <span v-if="!Object.hasOwn(packingLabels,activeTab)&&order.carrierBillNoticeState" class="bill-notice-status" :data-tone="customerNotice(order.carrierBillNoticeState).tone" data-testid="bill-notice-status">{{l({lo:'ໃບຝາກ',th:'ใบฝาก',en:'Bill'})}}: {{l(customerNotice(order.carrierBillNoticeState).label)}}</span></div>
        </div>
        <div class="queue-customer"><strong>{{order.customerName || order.orderNumber}}</strong><small>{{order.customerPhone}}</small><small class="queue-order-id" :class="{'primary-order-ref':!verifiedAnousithNumber(order)}" :title="order.orderNumber">Packdee · {{order.orderNumber}}</small><small v-if="order.pageId" class="source-line" :title="order.pageId">{{platformLabel(order.customerPlatform)}} · {{getPageName(order.pageId)}}</small><small v-else class="source-line">{{orderOriginLabel(order)}}</small></div>
        <div class="queue-total packing-payment-slot"><span v-if="order.codMerchantAdvanceLak" class="source-line">{{l({lo:"COD ຮ້ານຈ່າຍເອງ",th:"COD ร้านจ่ายเอง",en:"Merchant-funded COD"})}}</span><OrderPackingPayment :order="order"/></div>
        <label v-if="printSelecting" class="queue-print-choice"><input v-model="labelSelection" type="checkbox" :value="order.id" :disabled="labelSelection.length>=100&&!labelSelection.includes(order.id)" :aria-label="'Select label '+order.orderNumber"/><span>{{l({lo:'ເລືອກພິມບິນ',th:'เลือกพิมพ์บิล',en:'Select label'})}}</span></label>
        <div v-else class="queue-actions" data-testid="packing-status-actions">
          <button v-if="can('orders:update')&&packingLane(order)==='packing'" type="button" :disabled="!!packingBusy" @click="updatePacking(order,'pack')">{{l({lo:'ແພັກແລ້ວ',th:'แพ็กแล้ว',en:'Mark packed'})}}</button>
          <button v-if="can('orders:update')&&packingLane(order)==='packed'&&order.deliveryCourier&&(!supportsAutomaticShipping(order.deliveryCourier)&&!order.carrierSyncState||!!verifiedAnousithNumber(order))" type="button" :disabled="!!packingBusy" @click="requestHandoff(order)">{{order.deliveryCourier==='Store Pickup'?l({lo:'ລູກຄ້າຮັບເຄື່ອງແລ້ວ',th:'ลูกค้ามารับแล้ว',en:'Customer picked up'}):supportsAutomaticShipping(order.deliveryCourier)?l({lo:'ຂົນສົ່ງເອົາຂອງແລ້ວ',th:'ขนส่งมารับของแล้ว',en:'Courier collected'}):l({lo:'ສົ່ງແລ້ວ',th:'ส่งแล้ว',en:'Sent'})}}</button>
          <button v-if="can('orders:update')&&packingLane(order)==='packed'" type="button" :disabled="!!packingBusy" @click="updatePacking(order,'unpack')">{{l({lo:'ກັບໄປແພັກ',th:'กลับไปรอแพ็ก',en:'Undo packed'})}}</button>
          <button v-if="order.carrierSyncState==='accepted' && can('pages:connect')" type="button" :disabled="carrierChecking===order.id" @click="reconcileCarrier(order)">{{l({lo:'ກວດ Tracking',th:'ตรวจเลขพัสดุ',en:'Check tracking'})}}</button>
          <button v-if="can('pages:connect') && canPrepare(order) && !order.shipmentDraft" type="button" data-testid="prepare-shipment" @click="prepare(order)">{{prepareLabel}}</button>
          <button v-if="can('pages:connect')" type="button" @click="openStatusModal(order)">{{l({lo:'ອັບເດດສະຖານະ',th:'อัปเดตสถานะ',en:'Update status'})}}</button>
          <button type="button" data-testid="edit-shipment-draft" v-if="order.shipmentDraft && canPrepare(order) && can('pages:connect')" @click="prepare(order)">{{l({lo:'ແກ້ຮ່າງ',th:'แก้ไขร่าง',en:'Edit draft'})}}</button>
          <NuxtLink v-if="order.carrierFollowup&&(can('pages:read')||can('chat:read'))&&order.pageId&&order.senderId" class="followup-chat" :to="{path:'/live-chat',query:{c:conversationKey(order.pageId,order.senderId)}}">{{l({lo:'ເປີດແຊັດ',th:'เปิดแชท',en:'Open chat'})}}</NuxtLink>
          <button v-if="canCopyFollowup(order)&&(can('pages:connect')||can('chat:send'))" type="button" @click="copyFollowup(order)">{{l({lo:'ສຳເນົາຂໍ້ຄວາມ',th:'คัดลอกข้อความ',en:'Copy message'})}}</button>
          <NuxtLink v-if="order.carrierSubmittedAt&&verifiedAnousithNumber(order)&&can('orders:update')&&can('settings:update')" class="followup-chat" :to="{path:'/orders/redispatch',query:{order:order.id}}">{{l({lo:'Sync ບິນຂົນສົ່ງ',th:'Sync บิลขนส่ง',en:'Sync carrier bill'})}}</NuxtLink>
          <button type="button" aria-label="Order details" @click="openReceipt(order)"><v-icon icon="mdi-chevron-right" size="20"/></button>
        </div>
      </article>
    </section>

    </div>
    <ShipmentPreparation v-if="preparing" :key="preparing.id" :order="preparing" @close="preparing=undefined" @saved="savedDraft"/>
    <!-- Create Order Dialog -->
    <AppEditorDialog v-model="createDialog" max-width="680" scrollable :persistent="creating||manualHoldBusy||!!pendingManualOrder">
      <v-card class="dialog-card">
        <v-card-title class="dialog-header">
          <v-icon icon="mdi-cart-plus" class="mr-2" color="primary"/>
          {{ l({ lo: 'ສ້າງອໍເດີໃໝ່', th: 'สร้างออเดอร์ใหม่', en: 'Create New Order' }) }}
        </v-card-title>
        <v-card-text class="dialog-body"><fieldset :disabled="creating||!!pendingManualOrder" :inert="creating||!!pendingManualOrder" style="border:0;padding:0;margin:0;min-width:0">
          <p ref="manualStepTitle" class="step-progress" tabindex="-1">{{manualStep}} / 2 · {{manualStep===1?l({lo:'ສິນຄ້າ',th:'สินค้า',en:'Products'}):l({lo:'ຂົນສົ່ງ & ຊຳລະ',th:'จัดส่งและชำระเงิน',en:'Delivery & payment'})}}</p>
          <section v-show="manualStep===1" data-testid="manual-order-products">
          <v-select
            v-model="orderForm.warehouseId"
            :items="warehouses"
            item-title="name"
            item-value="id"
            :label="l({ lo: 'ຕັດສະຕ໋ອກຈາກສາງ / ໜ້າຮ້ານ *', th: 'ตัดสต็อกสินค้าจากคลัง / หน้าร้าน *', en: 'Deduct stock from warehouse/shop *' })"
            class="mb-3"
            density="compact"
            variant="outlined"
          >
            <template #item="{ props, item }">
              <v-list-item v-bind="props" :subtitle="`Code: ${(item as any).code || (item as any).raw?.code} · ${((item as any).type || (item as any).raw?.type) === 'shop' ? 'Shop' : 'Warehouse'}`"/>
            </template>
          </v-select>


          <!-- Step 2: Line Items -->
          <div class="form-section-title">
            <v-icon icon="mdi-package-variant" size="16" class="mr-1"/>
            {{ l({ lo: 'ເລືອກສິນຄ້າ', th: 'เลือกสินค้า', en: 'Order items' }) }}
          </div>

          <div class="product-picker-row mb-2">
            <v-select
              v-model="selectedProductToAdd"
              :items="products"
              item-title="name"
              return-object
              :label="l({ lo: 'ຄົ້ນຫາ ແລະ ເລືອກສິນຄ້າ', th: 'ค้นหาและเลือกสินค้า', en: 'Select product to add' })"
              placeholder="ເລືອກສິນຄ້າ..."
              density="compact"
              variant="outlined"
              hide-details
              class="flex-1"
            >
              <template #item="{ props, item }">
                <v-list-item
                  v-bind="props"
                  :subtitle="`ລາຄາ: ${formatMoney((item as any).salePrice ?? parseFloat((item as any).price), (item as any).currency || 'LAK')} · ${(item as any).colors ? `ສີ: ${(item as any).colors} · ` : ''}${(item as any).sizes ? `ເບີ: ${(item as any).sizes} · ` : ''}ສະຕ໋ອກ: ${(item as any).quantity ?? '—'}`"
                />
              </template>
            </v-select>
          </div>

          <!-- Color and Size Picker for Selected Product -->
          <div v-if="selectedProductToAdd && (availableColorsForSelected.length || availableSizesForSelected.length)" class="fields-row-2 mb-2 p-2 variant-select-box">
            <v-select
              v-if="availableColorsForSelected.length"
              v-model="selectedColorToAdd"
              :items="availableColorsForSelected"
              :label="l({ lo: 'ເລືອກສີ (Color)', th: 'เลือกสี (Color)', en: 'Select Color' })"
              density="compact"
              variant="outlined"
              hide-details
            />
            <v-select
              v-if="availableSizesForSelected.length"
              v-model="selectedSizeToAdd"
              :items="availableSizesForSelected"
              :label="l({ lo: 'ເລືອກເບີ / ໄຊສ໌ (Size)', th: 'เลือกเบอร์/ไซส์ (Size)', en: 'Select Size' })"
              density="compact"
              variant="outlined"
              hide-details
            />
          </div>

          <div class="d-flex justify-end mb-3">
            <v-btn
              color="primary"
              variant="tonal"
              :disabled="!selectedProductToAdd"
              @click="addProductToForm"
            >
              + {{ l({ lo: 'ເພີ່ມເຂົ້າອໍເດີ', th: 'เพิ่มเข้าออเดอร์', en: 'Add to Order' }) }}
            </v-btn>
          </div>

          <!-- Items Table -->
          <div v-if="orderForm.items.length" class="order-items-table mb-3">
            <div v-for="(it, idx) in orderForm.items" :key="`${it.productId}-${it.color || ''}-${it.size || ''}-${idx}`" class="order-item-row">
              <div class="item-pic" :style="it.productImage ? `background-image: url(${it.productImage})` : ''">
                <v-icon v-if="!it.productImage" icon="mdi-package-variant-closed" size="16"/>
              </div>
              <div class="item-info">
                <strong>{{ it.productName }}</strong>
                <div class="d-flex gap-1 flex-wrap align-center mt-1">
                  <small v-if="it.productCode" class="text-muted">#{{ it.productCode }}</small>
                  <span v-if="it.color" class="variant-tag-pill tag-color">
                    {{ l({ lo: 'ສີ', th: 'สี', en: 'Color' }) }}: {{ it.color }}
                  </span>
                  <span v-if="it.size" class="variant-tag-pill tag-size">
                    {{ l({ lo: 'ເບີ', th: 'เบอร์', en: 'Size' }) }}: {{ it.size }}
                  </span>
                </div>
              </div>
              <div class="item-qty-input">
                <button type="button" class="qty-btn" :aria-label="l({ lo: 'ຫຼຸດຈຳນວນ', th: 'ลดจำนวน', en: 'Decrease' })" @click="it.quantity > 1 ? it.quantity-- : removeFormItem(idx)">-</button>
                <NumericInput v-model.number="it.quantity"  min="1" :max="manualStock.available(it)" :aria-label="l({ lo: 'ຈຳນວນ', th: 'จำนวน', en: 'Quantity' })" class="qty-num"/>
                <button type="button" class="qty-btn" :aria-label="l({ lo: 'ເພີ່ມຈຳນວນ', th: 'เพิ่มจำนวน', en: 'Increase' })" :disabled="it.quantity>=(manualStock.available(it)??0)" @click="it.quantity++">+</button>
              </div>
              <div class="item-unit-price">
                <NumericInput :step="orderForm.currency==='LAK'?1:0.01" v-model.number="it.unitPrice" readonly  :aria-label="l({ lo: 'ລາຄາຕໍ່ໜ່ວຍ', th: 'ราคาต่อหน่วย', en: 'Unit Price' })" class="price-input" min="0"/>
                <small>{{ orderForm.currency }} · Stock {{manualStock.available(it)??"—"}}</small>
              </div>
              <div class="item-total">
                <strong>{{ formatMoney(it.quantity * it.unitPrice, orderForm.currency) }}</strong>
              </div>
              <button type="button" class="del-btn" @click="removeFormItem(idx)" title="Remove">
                <v-icon icon="mdi-close" size="16"/>
              </button>
            </div>
          </div>

          <strong>{{formatMoney(formSubtotal,orderForm.currency)}}</strong>
          </section>
          <section v-show="manualStep===2" data-testid="manual-order-delivery">
 <p v-if="orderForm.reservationId" class="text-caption" role="status">{{l({lo:"ຈອງ Stock ໄວ້ຮອດ",th:"จองสต็อกถึง",en:"Stock held until"})}} {{formatBusinessTime(orderForm.reservationExpiresAt)}}</p>
          <div class="order-step-summary"><div><strong>{{orderForm.items.length}} {{l({lo:'ລາຍການ',th:'รายการ',en:'items'})}} · {{formatMoney(formSubtotal,orderForm.currency)}}</strong><small v-for="(it,index) in orderForm.items" :key="index">{{it.productName}} · {{[it.color,it.size].filter(Boolean).join(' / ')}} × {{it.quantity}}</small></div><button type="button" @click="changeManualStep(1)">{{l({lo:'ແກ້ໄຂສິນຄ້າ',th:'แก้ไขสินค้า',en:'Edit items'})}}</button></div>
          <div class="fields-row-2 mb-2">
            <v-text-field
              v-model="orderForm.customerName"
              :label="l({ lo: 'ຊື່ລູກຄ້າ *', th: 'ชื่อลูกค้า *', en: 'Customer Name *' })"
              placeholder="ທ້າວ ສົມສັກ..."
              density="compact"
              variant="outlined"
              required
            />
            <v-text-field
              v-model="orderForm.customerPhone"
              :label="l({ lo: 'ເບີໂທລະສັບ *', th: 'เบอร์โทรศัพท์ *', en: 'Phone *' })"
              placeholder="020 xxxxxxxx"
              density="compact"
              variant="outlined"
              required
            />
          </div>

            <v-select
              v-model="orderForm.deliveryCourier"
              :items="couriers"
              item-title="label"
              item-value="value"
              :label="l({ lo: 'ບໍລິສັດຂົນສົ່ງ', th: 'บริษัทขนส่ง', en: 'Courier' })"
              density="compact"
              variant="outlined"
            />
          <v-textarea v-if="orderForm.deliveryCourier && orderForm.deliveryCourier!=='Anousith Express' && orderForm.deliveryCourier!=='Store Pickup'"
            v-model="orderForm.customerAddress"
            :label="l({ lo: 'ທີ່ຢູ່ຈັດສົ່ງສິນຄ້າ', th: 'ที่อยู่จัดส่งสินค้า', en: 'Delivery Address' })"
            placeholder="ບ້ານ, ເມືອງ, ແຂວງ (ຫຼື ຈຸດສົ່ງ Anousith/HAL)"
            rows="2"
            density="compact"
            variant="outlined"
            class="mb-3"
          />

          <template v-if="orderForm.deliveryCourier==='Anousith Express'">
          <AnousithPicker compact origin v-model:branch="orderForm.shippingOriginBranchId" :saved="manualOriginName"/>
          <label v-if="can('settings:update')&&orderForm.shippingOriginBranchId" class="d-flex align-center ga-2 py-2"><input type="checkbox" v-model="orderForm.rememberOrigin"> {{l({lo:'ຈື່ສາຂາຕົ້ນທາງຂອງສາງນີ້',th:'จำสาขาต้นทางของคลังนี้',en:'Remember origin for this warehouse'})}}</label>
          <AnousithPicker compact v-model:branch="draftBranch" v-model:category="draftCategory"/>
          </template>
          <!-- Step 3: Payment, Delivery & Calculation -->
          <div class="form-section-title">
            <v-icon icon="mdi-calculator" size="16" class="mr-1"/>
            {{ l({ lo: 'ຄ່າຈັດສົ່ງ, ສ່ວນຫຼຸດ ແລະ ການຊຳລະ', th: 'ค่าจัดส่ง ส่วนลด และการชำระเงิน', en: 'Delivery, Discount & Payment' }) }}
          </div>

          <div class="fields-row-3 mb-2">
            <NumericField :suffix="orderForm.currency" :step="orderForm.currency==='LAK'?1:0.01" v-if="orderForm.deliveryCourier!=='Store Pickup'"
              v-model.number="orderForm.shippingFee"
              min="0"
              :label="l({ lo: 'ຄ່າສົ່ງທີ່ເກັບຈາກລູກຄ້າ', th: 'ค่าส่งที่เก็บจากลูกค้า', en: 'Shipping charged to customer' })"
              density="compact"
              variant="outlined"
            />
            <NumericField :suffix="orderForm.currency" :step="orderForm.currency==='LAK'?1:0.01"
              v-model.number="orderForm.discount"
              min="0"
              :label="l({ lo: 'ສ່ວນຫຼຸດ', th: 'ส่วนลด', en: 'Discount' })"
              density="compact"
              variant="outlined"
            />
            <v-text-field
              v-model="orderForm.currency" readonly
              :label="l({ lo: 'ສະກຸນເງິນ', th: 'สกุลเงิน', en: 'Currency' })"
              density="compact"
              variant="outlined"
              maxlength="6"
            />
          </div>

          <div class="fields-row-2 mb-2">

            <v-text-field v-if="orderForm.deliveryCourier!=='Store Pickup' && !supportsAutomaticShipping(orderForm.deliveryCourier)"
              v-model="orderForm.deliveryTracking"
              :label="l({ lo: 'ເລກຕິດຕາມ (Tracking)', th: 'เลขพัสดุ (Tracking)', en: 'Tracking #' })"
              placeholder="AN123456LA"
              density="compact"
              variant="outlined"
            />
          </div>

          <div class="fields-row-2 mb-2">
            <v-select
              v-model="orderForm.paymentStatus"
              :disabled="orderForm.paymentMethod==='COD'"
              :items="[
                { value: 'paid', label: l({ lo: 'ຊຳລະເງິນແລ້ວ', th: 'ชำระเงินแล้ว', en: 'Paid' }) },
                { value: 'unpaid', label: l({ lo: 'ຍັງບໍ່ຊຳລະ (ລໍຖ້າ)', th: 'ยังไม่ชำระ (รอชำระ)', en: 'Unpaid' }) },
              ]"
              item-title="label"
              item-value="value"
              :label="l({ lo: 'ສະຖານະຊຳລະເງິນ', th: 'สถานะการชำระ', en: 'Payment Status' })"
              density="compact"
              variant="outlined"
            />
            <v-select
              v-model="orderForm.paymentMethod"
              :items="orderForm.deliveryCourier==='Store Pickup'?paymentMethods.filter(m=>m.value!=='COD'):paymentMethods"
              item-title="label"
              item-value="value"
              :label="l({ lo: 'ວິທີຊຳລະເງິນ', th: 'วิธีชำระเงิน', en: 'Payment Method' })"
              density="compact"
              variant="outlined"
            />
          </div>

          <p v-if="orderForm.paymentMethod==='COD'">{{l({lo:'ຍອດ COD',th:'ยอด COD',en:'COD amount'})}}: <strong>{{formatMoney(formTotal,orderForm.currency)}}</strong></p>
          <v-textarea
            v-model="orderForm.notes"
            :label="l({ lo: 'ໝາຍເຫດເພີ່ມເຕີມ', th: 'หมายเหตุเพิ่มเติม', en: 'Notes' })"
            placeholder="ລາຍລະອຽດ ຫຼື ຂໍ້ຄວາມພິເສດ..."
            rows="2"
            density="compact"
            variant="outlined"
            class="mb-3"
          />

          <!-- Summary Box -->
          <div class="order-summary-box">
            <div class="summary-line">
              <span>{{ l({ lo: 'ມູນຄ່າສິນຄ້າ (Subtotal):', th: 'มูลค่าสินค้า (Subtotal):', en: 'Subtotal:' }) }}</span>
              <span>{{ formatMoney(formSubtotal, orderForm.currency) }}</span>
            </div>
            <div class="summary-line">
              <span>{{ l({ lo: 'ຄ່າຈັດສົ່ງ (Shipping):', th: 'ค่าจัดส่ง (Shipping):', en: 'Shipping:' }) }}</span>
              <span>+ {{ formatMoney(orderForm.shippingFee, orderForm.currency) }}</span>
            </div>
            <div class="summary-line text-red">
              <span>{{ l({ lo: 'ສ່ວນຫຼຸດ (Discount):', th: 'ส่วนลด (Discount):', en: 'Discount:' }) }}</span>
              <span>- {{ formatMoney(orderForm.discount, orderForm.currency) }}</span>
            </div>
            <div class="summary-line total-highlight">
              <strong>{{ l({ lo: 'ຍອດລວມທັງໝົດ (Total Amount):', th: 'ยอดรวมทั้งหมด (Total Amount):', en: 'Total Amount:' }) }}</strong>
              <strong class="total-price">{{ formatMoney(formTotal, orderForm.currency) }}</strong>
            </div>
          </div>
          </section>
        </fieldset><p v-if="notice && noticeType==='error'" role="alert">{{notice}}</p></v-card-text>

        <v-card-actions class="dialog-actions">
          <v-btn variant="text" :disabled="creating||!!pendingManualOrder" @click="createDialog = false">
            {{ l({ lo: 'ຍົກເລີກ', th: 'ยกเลิก', en: 'Cancel' }) }}
          </v-btn>
          <v-spacer/>
          <v-btn v-if="manualStep===1" color="primary" :loading="manualHoldBusy" :disabled="manualHoldBusy||!orderForm.warehouseId||!orderForm.items.length||!manualStock.check(orderForm.items)" @click="changeManualStep(2)">{{l({lo:'ຕໍ່ໄປ · ການຈັດສົ່ງ',th:'ถัดไป · จัดส่ง',en:'Next · Delivery'})}}</v-btn>
          <v-btn v-if="manualStep===2"
            color="primary"
            :loading="creating"
            :disabled="creating||(!pendingManualOrder&&(!orderForm.deliveryCourier||!orderForm.customerName.trim() || !validOrderPhone(orderForm.customerPhone,orderForm.deliveryCourier) || orderForm.items.length === 0 || !manualStock.check(orderForm.items) || (orderForm.deliveryCourier==='Anousith Express' && !draftBranch)))"
            @click="submitCreateOrder"
          >
            <v-icon icon="mdi-check" class="mr-1"/>
            {{ pendingManualOrder ? l({lo:'ລອງອໍເດີເດີມ',th:'ลองออเดอร์เดิม',en:'Retry same order'}) : l({ lo: 'ຢືນຢັນສ້າງອໍເດີ (ຕັດສະຕ໋ອກ)', th: 'ยืนยันสร้างออเดอร์ (ตัดสต็อก)', en: 'Confirm Order (Deduct Stock)' }) }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </AppEditorDialog>

    <!-- Receipt / Order Detail Modal -->
    <AppEditorDialog v-model="receiptDialog" max-width="600">
      <v-card v-if="selectedOrder" class="receipt-card">
        <v-card-title class="receipt-header">
          <v-btn variant="text" icon="mdi-arrow-left" aria-label="Back to orders" @click="receiptDialog=false"/>
          <div class="receipt-title-box">
            <v-icon icon="mdi-receipt" color="primary" class="mr-2"/>
            <div>
              <h3 class="mb-0">{{ selectedOrder.origin==='pos'?l({lo:'ໃບບິນຂາຍ',th:'ใบเสร็จขายหน้าร้าน',en:'Sales receipt'}):l({ lo: 'ໃບບິນຄຳສັ່ງຊື້', th: 'ใบเสร็จรับเงิน', en: 'Order Receipt' }) }}</h3>

            </div>
          </div>
          <div class="receipt-identity">
            <span v-if="verifiedAnousithNumber(selectedOrder)" class="receipt-order-no" data-testid="primary-carrier-number"><v-icon icon="mdi-barcode" size="20"/> {{verifiedAnousithNumber(selectedOrder)}}</span>
            <span v-else-if="supportsAutomaticShipping(selectedOrder.deliveryCourier)" class="receipt-carrier-pending">{{l({lo:'ຍັງບໍ່ມີເລກບິນຂົນສົ່ງ',th:'ยังไม่มีเลขบิลขนส่งที่ยืนยัน',en:'No verified carrier bill number'})}}</span>
            <small v-if="supportsAutomaticShipping(selectedOrder.deliveryCourier)" class="receipt-internal-ref">Packdee · {{selectedOrder.orderNumber}}</small>
            <span v-else class="receipt-order-no">#{{selectedOrder.orderNumber}}</span>
          </div>
        </v-card-title>

        <v-card-text class="receipt-body">
          <div class="receipt-paper-head"><small>{{l({lo:'ວັນທີ',th:'วันที่',en:'Date'})}}</small><span>{{formatDate(selectedOrder.createdAt)}}</span></div>
          <section class="receipt-items-list receipt-packing-items"><h4><v-icon icon="mdi-package-variant-closed" size="19"/> {{selectedOrder.origin==='pos'||selectedOrder.fulfillmentStatus==='delivered'?l({lo:'ລາຍການສິນຄ້າ',th:'รายการสินค้า',en:'Items'}):l({lo:'ສິນຄ້າທີ່ຕ້ອງແພັກ',th:'สินค้าที่ต้องแพ็ก',en:'Items to pack'})}} <small>{{(selectedOrder.items||[]).reduce((n,item)=>n+Number(item.quantity||0),0)}} {{l({lo:'ອັນ',th:'ชิ้น',en:'items'})}}</small></h4>
            <ul class="queue-product-list"><li v-for="item in selectedOrder.items" :key="item.id"><div class="queue-product-image"><v-img v-if="packingItemImage(item)" :src="packingItemImage(item)" :alt="item.productName" cover width="44" height="44"><template #error><v-icon icon="mdi-package-variant-closed" size="23"/></template></v-img><v-icon v-else icon="mdi-package-variant-closed" size="23"/></div><div class="queue-product-info"><strong>{{item.productName}}</strong><div class="queue-variants"><span v-if="item.color">{{item.color}}</span><span v-if="item.size">{{item.size}}</span><small v-if="item.productCode">{{item.productCode}}</small></div><small>{{formatMoney(item.totalPrice,selectedOrder.currency)}}</small></div><b class="queue-product-qty">×{{item.quantity}}</b></li></ul>
          </section>
          <div v-if="canEditItems" class="recipient-edit">
            <v-btn v-if="!itemEditing" variant="text" color="primary" prepend-icon="mdi-pencil-outline" @click="openItemAmendment">{{l({lo:'ແກ້ລາຍການສິນຄ້າ',th:'แก้รายการสินค้า',en:'Edit items'})}}</v-btn>
            <form v-else class="recipient-edit-form" @submit.prevent="saveItemAmendment">
              <div v-for="(line,index) in amendLines" :key="line.itemId||index" class="amend-item-line">
                <div><strong>{{line.productName}}</strong><small>{{[line.color,line.size].filter(Boolean).join(' · ')}} · {{formatMoney(line.unitPrice,selectedOrder.currency)}}</small><small>Stock {{amendAvailable(line)??'—'}}</small></div>
                <NumericInput v-model.number="line.quantity" min="1" :max="amendAvailable(line)" :aria-label="l({lo:'ຈຳນວນ',th:'จำนวน',en:'Quantity'})" class="amend-qty" :disabled="itemBusy"/>
                <v-btn icon="mdi-close" variant="text" size="small" :aria-label="l({lo:'ເອົາອອກ',th:'เอาออก',en:'Remove'})" :disabled="itemBusy" @click="amendLines.splice(index,1)"/>
              </div>
              <v-autocomplete v-model="amendProduct" :items="amendProducts" return-object item-title="name" :label="l({lo:'ເພີ່ມສິນຄ້າ',th:'เพิ่มสินค้า',en:'Add product'})" :disabled="itemBusy" hide-details density="compact"/>
              <v-select v-if="amendProduct" v-model="amendVariant" :items="amendVariants" item-title="title" item-value="value" :label="l({lo:'ສີ / ຂະໜາດ',th:'สี / ไซซ์',en:'Color / size'})" :disabled="itemBusy" hide-details density="compact"/>
              <v-btn v-if="amendProduct" variant="tonal" color="primary" prepend-icon="mdi-plus" :disabled="!amendVariant||itemBusy" @click="addAmendLine">{{l({lo:'ເພີ່ມ',th:'เพิ่ม',en:'Add'})}}</v-btn>
              <div class="d-flex justify-space-between"><strong>{{l({lo:'ຍອດໃໝ່',th:'ยอดใหม่',en:'New total'})}}</strong><strong>{{formatMoney(amendTotal,selectedOrder.currency)}}</strong></div>
              <small>{{l({lo:'ກວດ Stock ກ່ອນບັນທຶກ. ຄ່າສົ່ງເກົ່າບໍ່ປ່ຽນ; ກວດຄືນແລະພິມບິນໃໝ່.',th:'ตรวจสต็อกก่อนบันทึก ค่าส่งเดิมไม่เปลี่ยน ตรวจแพ็กและพิมพ์บิลใหม่',en:'Stock is checked before saving. Agreed freight stays unchanged. Recheck packing and print an updated bill.'})}}</small>
              <v-alert v-if="itemError" type="error" density="compact">{{itemError}}</v-alert>
              <v-alert v-else-if="!amendStockOK&&!amendStock.loading.value" type="warning" density="compact">{{l({lo:'ກວດສິນຄ້າໃນສາງ',th:'ตรวจสินค้าในคลัง',en:'Check warehouse availability'})}}</v-alert>
              <div class="d-flex justify-end ga-2"><v-btn variant="text" :disabled="itemBusy" @click="itemEditing=false">{{l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'})}}</v-btn><v-btn type="submit" color="primary" :loading="itemBusy" :disabled="!amendStockOK||amendTotal<0">{{l({lo:'ບັນທຶກ',th:'บันทึก',en:'Save'})}}</v-btn></div>
            </form>
          </div>
          <div v-if="selectedOrder.origin!=='pos'" class="receipt-carrier-heading"><v-icon icon="mdi-truck-outline" size="22"/><div><strong>{{selectedOrder.deliveryCourier==='Store Pickup'?l({lo:'ຮັບເອງທີ່ຮ້ານ',th:'รับเองที่ร้าน',en:'Store pickup'}):selectedOrder.deliveryCourier||l({lo:'ຍັງບໍ່ເລືອກຂົນສົ່ງ',th:'ยังไม่เลือกขนส่ง',en:'No carrier selected'})}}</strong><small>{{visibleFulfillment(selectedOrder)}}</small></div></div>
          <div class="receipt-paper-route" v-if="selectedOrder.deliveryCourier&&selectedOrder.deliveryCourier!=='Store Pickup'">
           <div><small>{{l({lo:'ຕົ້ນທາງ',th:'ต้นทาง',en:'Origin'})}}</small><strong>{{selectedOrder.shipmentDraft?.originBranchName||selectedOrder.shippingOriginBranchName||senderShopAddress||'—'}}</strong></div>
           <v-icon icon="mdi-arrow-right" size="20"/>
           <div><small>{{l({lo:'ປາຍທາງ',th:'ปลายทาง',en:'Destination'})}}</small><strong>{{selectedOrder.carrierCurrentBranch||selectedOrder.branchName||'—'}}</strong></div>
          </div>
          <section class="receipt-payment-summary"><h4>{{selectedOrder.origin==='pos'?l({lo:'ການຊຳລະ',th:'การชำระเงิน',en:'Payment'}):l({lo:'ການຊຳລະ ແລະຄ່າຝາກ',th:'การชำระและค่าฝาก',en:'Payment and freight'})}}</h4><OrderPackingPayment :order="selectedOrder"/></section>
          <div class="receipt-paper-people">
           <div><small>{{l({lo:'ຈາກ',th:'จาก',en:'From'})}}</small><strong>{{senderShopName||'—'}}</strong><span>{{senderShopPhone}}</span></div>
           <div><small>{{l({lo:'ເຖິງ',th:'ถึง',en:'To'})}}</small><strong>{{selectedOrder.customerName||'—'}}</strong><span>{{selectedOrder.customerPhone}}</span></div>
          </div>
          <p v-if="selectedOrder.carrierCurrentBranchAddress||addressAfterRoute(selectedOrder.branchName,selectedOrder.customerAddress)" class="receipt-paper-address">{{selectedOrder.carrierCurrentBranch?selectedOrder.carrierCurrentBranchAddress:addressAfterRoute(selectedOrder.branchName,selectedOrder.customerAddress)}}</p>
          <div v-if="canEditRecipient" class="recipient-edit">
            <v-btn v-if="!recipientEditing" variant="text" color="primary" prepend-icon="mdi-pencil-outline" @click="editRecipient">{{l({lo:'ແກ້ໄຂຜູ້ຮັບ',th:'แก้ไขผู้รับ',en:'Edit recipient'})}}</v-btn>
            <form v-else class="recipient-edit-form" @submit.prevent="saveRecipient">
              <v-text-field v-model="recipientForm.customerName" :label="l({lo:'ຊື່ຜູ້ຮັບ',th:'ชื่อผู้รับ',en:'Recipient name'})" maxlength="255" :disabled="recipientBusy" required/>
              <v-text-field v-model="recipientForm.customerPhone" :label="l({lo:'ເບີໂທ',th:'เบอร์โทร',en:'Phone'})" type="tel" inputmode="tel" :disabled="recipientBusy" required/>
              <v-textarea v-model="recipientForm.customerAddress" :label="l({lo:'ທີ່ຢູ່',th:'ที่อยู่',en:'Address'})" rows="2" maxlength="2000" :disabled="recipientBusy"/>
              <small>{{l({lo:'ບິນຮ່າງຈະຖືກລ້າງ ແລະຕ້ອງກວດການແພັກໃໝ່. ບໍ່ປ່ຽນສາຂາ ຫຼືຍອດເງິນ.',th:'ล้างบิลร่างและให้ตรวจแพ็กใหม่ ไม่เปลี่ยนสาขาหรือยอดเงิน',en:'Resets the shipment draft and packing check. Branch and money stay unchanged.'})}}</small>
              <v-alert v-if="recipientError" type="error" density="compact">{{recipientError}}</v-alert>
              <div class="d-flex justify-end ga-2"><v-btn variant="text" :disabled="recipientBusy" @click="recipientEditing=false">{{l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'})}}</v-btn><v-btn type="submit" color="primary" :loading="recipientBusy" :disabled="!recipientForm.customerName.trim()||!recipientForm.customerPhone.trim()">{{l({lo:'ບັນທຶກ',th:'บันทึก',en:'Save'})}}</v-btn></div>
            </form>
          </div>
          <div class="receipt-calculations">
            <div v-if="receiptShowSubtotal(selectedOrder)" class="rc-line">
              <span>{{ l({ lo: 'ລວມສິນຄ້າ:', th: 'รวมสินค้า:', en: 'Subtotal:' }) }}</span>
              <span>{{ formatMoney(selectedOrder.subtotal, selectedOrder.currency) }}</span>
            </div>
            <div v-if="selectedOrder.shippingFee>0" class="rc-line">
              <span>{{ l({ lo: 'ຄ່າສົ່ງໃນອໍເດີ:', th: 'ค่าส่งในออเดอร์:', en: 'Order shipping charge:' }) }}</span>
              <span>{{ formatMoney(selectedOrder.shippingFee, selectedOrder.currency) }}</span>
            </div>
            <div v-if="selectedOrder.discount" class="rc-line text-red">
              <span>{{ l({ lo: 'ສ່ວນຫຼຸດ:', th: 'ส่วนลด:', en: 'Discount:' }) }}</span>
              <span>-{{ formatMoney(selectedOrder.discount, selectedOrder.currency) }}</span>
            </div>
            <div class="rc-line rc-total">
              <strong>{{ l({ lo: 'ຍອດອໍເດີ:', th: 'ยอดออเดอร์:', en: 'Order total:' }) }}</strong>
              <strong>{{ formatMoney(selectedOrder.totalAmount, selectedOrder.currency) }}</strong>
            </div>
            <template v-if="receiptCash"><div class="rc-line"><span>{{l({lo:'ຮັບເງິນສົດ',th:'รับเงินสด',en:'Cash received'})}}</span><span>{{formatMoney(receiptCash!.received,selectedOrder.currency)}}</span></div><div v-if="receiptCash.change!==null" class="rc-line"><span>{{l({lo:'ເງິນທອນ',th:'เงินทอน',en:'Change'})}}</span><span>{{formatMoney(receiptCash!.change,selectedOrder.currency)}}</span></div></template>
          </div>

          <section v-if="receiptEvidence && can('analytics:read') && can('settings:update')" class="receipt-evidence">
            <details v-if="can('analytics:read') && can('settings:update')" class="receipt-costs"><summary>{{l({lo:'ຕົ້ນທຶນຂົນສົ່ງ ແລະ COD ຂອງຮ້ານ',th:'ต้นทุนขนส่งและ COD ของร้าน',en:'Shop carrier costs and COD records'})}}</summary>
              <dl>
                <div><dt>{{l({lo:'ຄ່າຂົນສົ່ງຈິງ',th:'ค่าขนส่งจริง',en:'Actual freight recorded'})}}</dt><dd>{{receiptEvidence.actualFreight===null?'—':formatMoney(receiptEvidence.actualFreight,selectedOrder.currency)}}</dd></div>
                <div><dt>{{l({lo:'ຄ່າທຳນຽມ',th:'ค่าธรรมเนียม',en:'Fees recorded'})}}</dt><dd>{{receiptEvidence.fees===null?'—':formatMoney(receiptEvidence.fees,selectedOrder.currency)}}</dd></div>
                <div v-if="receiptEvidence.returnFee!==null"><dt>{{l({lo:'ຄ່າຕີກັບ',th:'ค่าตีกลับ',en:'Return fee'})}}</dt><dd>{{formatMoney(receiptEvidence.returnFee,selectedOrder.currency)}}</dd></div>
                <div v-if="selectedOrder.isCod"><dt>{{l({lo:'COD ຮັບສຸດທິທີ່ບັນທຶກ',th:'COD รับสุทธิที่บันทึก',en:'Recorded COD net received'})}}</dt><dd>{{receiptEvidence.recordedCODNet===null?'—':formatMoney(receiptEvidence.recordedCODNet,'LAK')}}</dd></div>
              </dl>
            </details>
          </section>
          <label v-if="can('orders:update')&&packingLane(selectedOrder)&&packingLane(selectedOrder)!=='handedOff'" class="dispatch-filter">{{l({lo:'ວັນສົ່ງ',th:'วันส่ง',en:'Dispatch date'})}}<input type="date" :value="scheduledDispatchDate(selectedOrder)" :disabled="!!packingBusy" @change="updatePacking(selectedOrder,'schedule',($event.target as HTMLInputElement).value)"></label>
          <div class="receipt-paper-status"><strong>{{visibleFulfillment(selectedOrder)}} · {{payment(selectedOrder)}}</strong><span>{{orderBillDescription(selectedOrder)}}<template v-if="receiptEvidence?.trackingVerified"> · {{selectedOrder.deliveryTracking}}</template></span><small v-if="selectedOrder.deliveryTracking&&!receiptEvidence?.trackingVerified&&supportsAutomaticShipping(selectedOrder.deliveryCourier)">{{l({lo:'Tracking ຍັງບໍ່ຢືນຢັນ',th:'เลขพัสดุยังไม่ยืนยัน',en:'Unverified tracking'})}}</small></div>
          <details v-if="selectedOrder.origin!=='pos'" class="order-source"><summary>{{l({lo:'ການຂົນສົ່ງແລະແຈ້ງບິນ',th:'การขนส่งและแจ้งบิล',en:'Shipping and bill notice'})}}</summary><div class="detail-route">
            <small v-if="selectedOrder.carrierTrackingCheckedAt">{{l({lo:'Sync ຫຼ້າສຸດ',th:'ซิงค์ล่าสุด',en:'Last sync'})}}: {{formatDate(selectedOrder.carrierTrackingCheckedAt)}}</small>
            <small v-if="selectedOrder.orderNoticeState">{{l({lo:'ຢືນຢັນ Order',th:'ยืนยันออเดอร์',en:'Order confirmation'})}}: {{l(customerNotice(selectedOrder.orderNoticeState).label)}}</small>
            <small v-if="selectedOrder.carrierBillNoticeAt">{{formatDate(selectedOrder.carrierBillNoticeAt)}}</small>
            <small v-if="selectedOrder.carrierParcelId">ID: {{selectedOrder.carrierParcelId}}</small>
            <a v-if="selectedOrder.labelUrl" :href="selectedOrder.labelUrl" target="_blank" rel="noopener noreferrer">Label</a>
            <span v-if="selectedOrder.carrierBillNoticeState" class="bill-notice-status" :data-tone="customerNotice(selectedOrder.carrierBillNoticeState).tone">{{l({lo:'ໃບຝາກ',th:'ใบฝาก',en:'Bill'})}}: {{l(customerNotice(selectedOrder.carrierBillNoticeState).label)}}</span>
            <small v-if="selectedOrder.carrierBillNoticeState && customerNotice(selectedOrder.carrierBillNoticeState).hint">{{l(customerNotice(selectedOrder.carrierBillNoticeState).hint!)}}</small>
            <a v-if="officialNoticeBill(selectedOrder)" :href="officialNoticeBill(selectedOrder)" target="_blank" rel="noopener noreferrer">{{l({lo:'ເບິ່ງໃບຝາກຂົນສົ່ງ',th:'ดูใบฝากขนส่ง',en:'View official carrier bill'})}}</a>
            <span v-if="selectedOrder.shipmentDraft && canPrepare(selectedOrder)">{{statusNames.drafts}} · {{selectedOrder.shipmentDraft.recipient}} · {{selectedOrder.shipmentDraft.phone}}</span>
            <button v-if="can('pages:connect') && canPrepare(selectedOrder)" type="button" @click="prepare(selectedOrder)">{{selectedOrder.shipmentDraft?statusNames.drafts:prepareLabel}} · Anousith <v-icon icon="mdi-arrow-right" size="18"/></button>
          </div></details>
          <details class="order-source"><summary>{{l({lo:'ທີ່ມາ ແລະ ຂໍ້ມູນຮ້ານ',th:'ที่มาและร้านค้า',en:'Source and shop details'})}}</summary>
          <p>{{ visibleFulfillment(selectedOrder) }} · {{ payment(selectedOrder) }} · {{ selectedOrder.warehouse?.name }}</p>
          <p>{{orderOriginLabel(selectedOrder)}} · <template v-if="selectedOrder.customerPlatform">{{platformLabel(selectedOrder.customerPlatform)}}</template><template v-if="selectedOrder.pageId"> · {{getPageName(selectedOrder.pageId)}} <small>({{selectedOrder.pageId}})</small></template></p>
          <p>{{selectedOrder.verifiedAd ? 'Ad '+selectedOrder.verifiedAd+' · '+(selectedOrder.adAccount || 'Unknown account') : 'Unattributed'}}</p>
          <p v-if="selectedOrder.branchId">{{selectedOrder.branchName}} · {{selectedOrder.branchAddress}}</p>
          <p v-if="selectedOrder.carrierCategoryId">{{selectedOrder.carrierCategoryTitle}}</p>
          <div class="receipt-meta">
            <div>
              <small>{{ l({ lo: 'ຮ້ານຄ້າ / Shop:', th: 'ร้านค้า / Shop:', en: 'Shop:' }) }}</small>
              <strong class="text-primary">{{ senderShopName }}</strong>
            </div>
            <div>
              <small>{{ l({ lo: 'ເບີໂທຮ້ານ / Tel:', th: 'เบอร์โทรร้าน / Tel:', en: 'Shop Tel:' }) }}</small>
              <span>{{ senderShopPhone }}</span>
            </div>
            <div>
              <small>{{ l({ lo: 'ວັນທີ:', th: 'วันที่:', en: 'Date:' }) }}</small>
              <span>{{ formatDate(selectedOrder.createdAt) }}</span>
            </div>
          </div>

          </details>
        </v-card-text>

        <v-card-actions class="receipt-actions">
          <v-btn variant="outlined" prepend-icon="mdi-content-copy" @click="copyReceiptText">
            {{ copiedReceipt ? l({ lo: 'ຄັດລອກແລ້ວ! ✓', th: 'คัดลอกแล้ว! ✓', en: 'Copied! ✓' }) : l({ lo: 'ຄັດລອກບິນ', th: 'คัดลอกข้อความใบเสร็จ', en: 'Copy Receipt Text' }) }}
          </v-btn>
          <v-btn color="primary" variant="flat" prepend-icon="mdi-file-pdf-box" :loading="printingReceipt" @click="printSalesReceipt">{{l({lo:'PDF ບິນຂາຍ',th:'PDF บิลขาย',en:'Sales bill PDF'})}}</v-btn>
          <v-btn v-if="receiptPDFUrl" :href="receiptPDFUrl" :download="receiptPDFFilename" prepend-icon="mdi-download" color="primary" variant="outlined">{{l({lo:'ດາວໂຫຼດ PDF',th:'ดาวน์โหลด PDF',en:'Download PDF'})}}</v-btn>
          <v-btn v-if="printableOrder(selectedOrder)" color="primary" variant="text" prepend-icon="mdi-printer" @click="openWaybill(selectedOrder)">
            {{ l({ lo: 'ພິມສະຕິກເກີ', th: 'พิมพ์สติกเกอร์', en: 'Print label' }) }}
          </v-btn>
          <v-spacer/>
          <v-btn v-if="can('pages:connect')&&!(selectedOrder.origin==='pos'&&selectedOrder.fulfillmentStatus==='delivered')" color="primary" variant="flat" @click="receiptDialog=false;openStatusModal(selectedOrder)">{{l({lo:'ອັບເດດ',th:'อัปเดต',en:'Update'})}}</v-btn>
          <v-btn v-else color="primary" @click="receiptDialog = false">
            {{ l({ lo: 'ປິດ', th: 'ปิด', en: 'Close' }) }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </AppEditorDialog>

    <Teleport to="body">
      <section v-if="printingReceipt&&selectedOrder" id="pos-receipt-print">
        <h2>{{senderShopName}}</h2>
        <p v-if="senderShopPhone">{{senderShopPhone}}</p><p v-if="senderShopAddress">{{senderShopAddress}}</p>
        <h3>{{selectedOrder.origin==='pos'?l({lo:'ໃບບິນຂາຍ',th:'บิลขาย',en:'Sales bill'}):l({lo:'ໃບບິນສັ່ງຊື້',th:'ใบสั่งซื้อ',en:'Order bill'})}}</h3><p class="pos-print-id">{{selectedOrder.orderNumber}}</p><p>{{formatDate(selectedOrder.createdAt)}}</p>
        <p>{{selectedOrder.origin==='pos'&&selectedOrder.customerName==='Walk-in'?l({lo:'ລູກຄ້າໜ້າຮ້ານ',th:'ลูกค้าหน้าร้าน',en:'Walk-in'}):selectedOrder.customerName}}</p>
        <div v-for="line in selectedOrder.items" :key="line.id" class="pos-print-line"><div>{{line.productName}} <span>{{[line.color,line.size].filter(Boolean).join(' · ')}}</span><small>{{line.quantity}} × {{formatMoney(line.unitPrice,selectedOrder.currency)}}</small></div><strong>{{formatMoney(line.totalPrice,selectedOrder.currency)}}</strong></div>
        <div v-if="receiptShowSubtotal(selectedOrder)" class="pos-print-total"><span>{{l({lo:'ລວມສິນຄ້າ',th:'รวมสินค้า',en:'Subtotal'})}}</span><strong>{{formatMoney(selectedOrder.subtotal,selectedOrder.currency)}}</strong></div>
        <div v-if="selectedOrder.discount" class="pos-print-total"><span>{{l({lo:'ສ່ວນຫຼຸດ',th:'ส่วนลด',en:'Discount'})}}</span><strong>-{{formatMoney(selectedOrder.discount,selectedOrder.currency)}}</strong></div>
        <div v-if="selectedOrder.shippingFee" class="pos-print-total"><span>{{l({lo:'ຄ່າສົ່ງ',th:'ค่าจัดส่ง',en:'Shipping'})}}</span><strong>{{formatMoney(selectedOrder.shippingFee,selectedOrder.currency)}}</strong></div>
        <div class="pos-print-total"><b>{{l({lo:'ຍອດລວມ',th:'ยอดรวม',en:'Total'})}}</b><b>{{formatMoney(selectedOrder.totalAmount,selectedOrder.currency)}}</b></div>
        <template v-if="receiptCash"><div class="pos-print-total"><span>{{l({lo:'ຮັບເງິນສົດ',th:'รับเงินสด',en:'Cash received'})}}</span><span>{{formatMoney(receiptCash!.received,selectedOrder.currency)}}</span></div><div v-if="receiptCash.change!==null&&receiptCash.change>0" class="pos-print-total"><span>{{l({lo:'ເງິນທອນ',th:'เงินทอน',en:'Change'})}}</span><span>{{formatMoney(receiptCash!.change,selectedOrder.currency)}}</span></div></template>
        <template v-if="selectedOrder.isCod&&receiptEvidence"><div class="pos-print-total"><span>{{l({lo:'ຍອດ COD',th:'ยอด COD',en:'COD amount'})}}</span><strong>{{receiptEvidence.cod===null?'—':formatMoney(receiptEvidence.cod,selectedOrder.currency)}}</strong></div><div v-if="(receiptEvidence.prepaid??0)>0" class="pos-print-total"><span>{{l({lo:'ຈ່າຍລ່ວງໜ້າ',th:'จ่ายล่วงหน้า',en:'Prepaid'})}}</span><strong>{{formatMoney(receiptEvidence.prepaid,selectedOrder.currency)}}</strong></div></template>
        <p class="pos-print-payment">{{payment(selectedOrder)}}<template v-if="!selectedOrder.isCod"> · {{l(receiptMethodLabel(selectedOrder.paymentMethod))}}</template></p>
        <p v-if="selectedOrder.fulfillmentStatus==='cancelled'||selectedOrder.fulfillmentStatus==='returned'">{{visibleFulfillment(selectedOrder)}}</p>
      </section>
    </Teleport>

    <AppEditorDialog :model-value="!!unpaidPickupOrder" max-width="440" @update:model-value="value=>{if(!value)unpaidPickup=undefined}">
      <v-card v-if="unpaidPickupOrder">
        <v-card-title>{{l({lo:'ລູກຄ້າຮັບແລ້ວ ແຕ່ຍັງບໍ່ຈ່າຍ',th:'ลูกค้ารับแล้ว แต่ยังไม่ชำระ',en:'Pickup payment still outstanding'})}}</v-card-title>
        <v-card-text><strong>{{unpaidPickupOrder.customerName}} · {{unpaidPickupOrder.totalAmount.toLocaleString('en-US')}} {{unpaidPickupOrder.currency}}</strong><p class="mt-2">{{l({lo:'ຢືນຢັນຮັບສິນຄ້າຈະບໍ່ນັບເປັນເງິນຮັບ. ຖ້າຈ່າຍແລ້ວ ບັນທຶກການຊຳລະກ່ອນ.',th:'ยืนยันรับสินค้าไม่ใช่รับเงิน หากจ่ายแล้วให้บันทึกเงินก่อน',en:'Pickup does not record payment. If money was received, record it first.'})}}</p></v-card-text>
        <v-card-actions class="flex-wrap"><v-btn variant="text" @click="unpaidPickup=undefined">{{l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'})}}</v-btn><v-btn v-if="can('pages:connect')" color="primary" variant="tonal" @click="reviewPickupPayment">{{l({lo:'ກວດຊຳລະ',th:'ตรวจชำระ',en:'Check payment'})}}</v-btn><v-btn color="warning" variant="tonal" @click="confirmUnpaidPickup">{{l({lo:'ຮັບແລ້ວ · ຍັງຄ້າງເງິນ',th:'รับแล้ว · ยังไม่จ่าย',en:'Picked up · unpaid'})}}</v-btn></v-card-actions>
      </v-card>
    </AppEditorDialog>

    <!-- Change Status Dialog -->
    <AppEditorDialog v-model="statusDialog" max-width="560" :persistent="updatingStatus || carrierBusy">
      <v-card class="dialog-card order-editor">
        <v-card-title class="dialog-header">
          <v-icon icon="mdi-truck-outline" class="mr-2" color="primary"/>
          {{ l({ lo: 'ປ່ຽນສະຖານະອໍເດີ', th: 'เปลี่ยนสถานะออเดอร์', en: 'Change Order Status' }) }}
        </v-card-title>
        <v-card-text class="dialog-body">
          <div class="edit-summary">{{shipmentOrder?.customerName}} · {{shipmentOrder?.orderNumber}}</div>
          <nav class="work-lanes">
           <button type="button" :aria-pressed="editMode==='tracking'" @click="editMode='tracking'">{{l({lo:'ຈັດສົ່ງ',th:'จัดส่ง',en:'Fulfillment'})}}</button>
           <button type="button" :aria-pressed="editMode==='payment'" @click="editMode='payment'">{{l({lo:'ການເງິນ ແລະ COD',th:'ชำระเงินและ COD',en:'Payments and COD'})}}</button>
          </nav>
          <section v-show="editMode==='tracking'">
          <p v-if="providerLocked&&shipmentOrder" class="text-caption" role="status">{{visibleFulfillment(shipmentOrder)}} · {{l({lo:'ລໍຂົນສົ່ງຢືນຢັນສະຖານະ. ກົດ Sync ເພື່ອກວດ.',th:'รอขนส่งยืนยันสถานะ กด Sync เพื่อตรวจ',en:'Carrier confirms status. Sync to check.'})}}</p>
          <v-select
            v-model="statusForm.fulfillmentStatus"
            :disabled="providerLocked||terminalOrder"
            :items="[
              { value: 'pending', label: l({ lo: 'ລໍຖ້າດຳເນີນການ (Pending)', th: 'รอดำเนินการ (Pending)', en: 'Pending' }) },
              { value: 'confirmed', label: l({ lo: 'ຢືນຢັນແລ້ວ / ຕຽມແພັກ (Confirmed)', th: 'ยืนยันแล้ว / เตรียมแพ็ค (Confirmed)', en: 'Confirmed' }) },
              { value: 'shipping', label: l({ lo: 'ກຳລັງຈັດສົ່ງ (Shipping)', th: 'กำลังจัดส่ง (Shipping)', en: 'Shipping' }) },
              { value: 'returned', label:'Returned' },
              { value: 'delivered', label: l({ lo: 'ຈັດສົ່ງສຳເລັດ (Delivered)', th: 'จัดส่งสำเร็จ (Delivered)', en: 'Delivered' }) },
              { value: 'cancelled', label: l({ lo: 'ຍົກເລີກແລ້ວ', th: 'ยกเลิกแล้ว', en: 'Cancelled' }) },
            ].filter(item=>(item.value!=='cancelled'||shipmentOrder?.fulfillmentStatus==='cancelled')&&(!supportsAutomaticShipping(statusForm.deliveryCourier)||providerLocked||['pending','confirmed','cancelled'].includes(item.value)))"
            item-title="label"
            item-value="value"
            :label="l({ lo: 'ສະຖານະການຈັດສົ່ງ', th: 'สถานะการจัดส่ง', en: 'Fulfillment Status' })"
            class="mb-3"
            density="compact"
            variant="outlined"
          />

          <div v-if="can('orders:delete') && shipmentOrder" class="mb-3">
            <v-btn v-if="!cancelBlocked&&!cancelPanel" type="button" variant="text" color="error" prepend-icon="mdi-close-circle-outline" @click="cancelPanel=true;cancelConfirm=false">{{l({lo:'ຍົກເລີກອໍເດີ',th:'ยกเลิกออเดอร์',en:'Cancel order'})}}</v-btn>
            <p v-else-if="cancelBlocked" class="text-caption" role="status">{{ cancelBlockText }}</p>
            <v-alert v-if="cancelPanel&&!cancelBlocked" type="warning" variant="tonal">
              <strong>{{l({lo:'ຍືນຍັນການຍົກເລີກ',th:'ยืนยันการยกเลิก',en:'Confirm cancellation'})}}</strong>
              <p>{{l({lo:'ລະບົບຄືນ Stock ທີ່ຕັດຈິງເທື່ອດຽວ. ບໍ່ຍົກເລີກບິນຂົນສົ່ງ ຫຼື ຄືນເງິນອັດຕະໂນມັດ.',th:'คืนเฉพาะ Stock ที่ตัดจริงหนึ่งครั้ง ไม่ยกเลิกบิลขนส่งหรือคืนเงินอัตโนมัติ',en:'Restore verified deducted stock once. No carrier cancellation or automatic refund.'})}}</p>
              <p v-if="shipmentOrder.paymentStatus==='paid'||Number(shipmentOrder.prepaidAmount||0)>0">{{l({lo:'ມີເງິນຮັບແລ້ວ. ຕ້ອງບັນທຶກການຄືນເງິນຈິງແຍກຕ່າງຫາກ.',th:'รับเงินแล้ว ต้องบันทึกการคืนเงินจริงแยกต่างหาก',en:'Payment already received. Record any actual refund separately.'})}}</p>
              <v-checkbox v-model="cancelConfirm" hide-details :label="l({lo:'ເຄື່ອງຍັງຢູ່ໃນຮ້ານ',th:'ยืนยันสินค้ายังอยู่ที่ร้าน',en:'Goods are still in the shop'})"/>
              <v-btn variant="text" :disabled="updatingStatus" @click="cancelPanel=false;cancelConfirm=false">{{l({lo:'ກັບຄືນ',th:'ย้อนกลับ',en:'Back'})}}</v-btn>
              <v-btn type="button" color="error" :loading="updatingStatus" :disabled="!cancelConfirm||updatingStatus||carrierBusy" @click="cancelLocalOrder">{{l({lo:'ຢືນຢັນຍົກເລີກ',th:'ยืนยันยกเลิก',en:'Confirm cancel'})}}</v-btn>
            </v-alert>
          </div>

          <v-select
            v-model="statusForm.deliveryCourier"
            :items="couriers"
            item-title="label"
            item-value="value"
            :label="l({ lo: 'ບໍລິສັດຂົນສົ່ງ', th: 'บริษัทขนส่ง', en: 'Courier' })"
            class="mb-3"
            density="compact"
            variant="outlined"
          />

          <AnousithPicker v-if="statusForm.deliveryCourier==='Anousith Express'" v-model:branch="shipment.branch" v-model:category="shipment.category" :saved="shipment.saved"/>
          <v-text-field
            v-model="statusForm.deliveryTracking"
            :label="l({ lo: 'ເລກພັດສະດຸ / Tracking Code', th: 'เลขพัสดุ / Tracking Code', en: 'Tracking Number' })"
             :placeholder="statusForm.deliveryCourier==='Anousith Express'?'8260000000000':'Tracking Code'"
            :inputmode="statusForm.deliveryCourier==='Anousith Express'?'numeric':'text'"
            class="mb-3"
            density="compact"
            variant="outlined"
          />

          <div v-if="statusForm.deliveryCourier==='Anousith Express' && can('orders:update')" class="mb-4">
            <v-btn v-if="shipmentOrder?.deliveryTracking && !shipmentOrder.carrierSyncState" variant="text" color="warning" @click="statusForm.deliveryTracking=''">{{l({lo:'ລ້າງເລກທີ່ຜິດ (ບໍ່ແມ່ນຍົກເລີກພັດສະດຸ)',th:'ล้างเลขที่ผิด (ไม่ยกเลิกพัสดุ)',en:'Clear incorrect number (does not cancel parcel)'})}}</v-btn>
            <p>{{l({lo:'ໃສ່ເລກບິນຈາກ Anousith ແລ້ວກົດກວດ. ຖ້າເລກເກົ່າຜິດ ໃຫ້ລ້າງເລກ ແລະກົດອັບເດດ ກ່ອນກຽມຝາກ.',th:'ตรวจเลขใบส่งที่จองแล้วและบันทึกสถานะทันที',en:'Enter a carrier-issued tracking number and press Verify. To remove an incorrect old number, clear it and save Update before preparing a shipment.'})}}</p>
            <v-btn :loading="carrierBusy" :disabled="!validCarrierTracking(statusForm.deliveryTracking.trim()) || updatingStatus" color="primary" variant="tonal" @click="syncAnousith">{{l({lo:'ກວດພັດສະດຸ',th:'ตรวจพัสดุ',en:'Verify and sync tracking'})}}</v-btn>
            <NuxtLink v-if="can('settings:update')" class="d-block" :to="{path:'/settings/anousith',query:{from:'orders'}}">Merchant connection</NuxtLink>
            <p role="status">{{ carrierNotice }}</p>
          </div>
          <p>{{l({lo:'ປ້ອນສະເພາະຂໍ້ມູນທີ່ຂົນສົ່ງອອກໃຫ້',th:'กรอกข้อมูลที่ขนส่งออกให้เท่านั้น',en:'Manual entry · Carrier-issued details only'})}}</p>
          <v-text-field v-model="shipment.labelUrl" label="Label URL (HTTPS)" />
          <v-text-field v-if="shipment.link" readonly :model-value="shipment.link" label="Private status link" />
          </section>
          <section v-show="editMode==='payment'">
           <p class="edit-summary">{{shipmentOrder?payment(shipmentOrder):''}} · {{formatMoney(shipmentOrder?.totalAmount,shipmentOrder?.currency)}}</p>
          <v-select
            v-model="statusForm.paymentStatus"
            :items="[
              { value: 'unpaid', label: l({ lo: 'ຍັງບໍ່ຊຳລະ (Unpaid)', th: 'ยังไม่ชำระ (Unpaid)', en: 'Unpaid' }) },
              { value: 'paid', label: l({ lo: 'ຊຳລະແລ້ວ (Paid)', th: 'ชำระแล้ว (Paid)', en: 'Paid' }) },
              { value: 'refunded', label: l({ lo: 'ຄືນເງິນ (Refunded)', th: 'คืนเงิน (Refunded)', en: 'Refunded' }) },
            ]"
            item-title="label"
            item-value="value"
            :label="l({ lo: 'ສະຖານະການຊຳລະເງິນ', th: 'สถานะการชำระเงิน', en: 'Payment Status' })"
            class="mb-3"
            density="compact"
            variant="outlined"
          />

          <NumericField :suffix="shipmentOrder?.currency || 'LAK'" :step="shipmentOrder?.currency==='LAK'?1:0.01" as-string v-model="shipment.actualShipping"  min="0" :label="l({lo:'ຄ່າຂົນສົ່ງຈິງ ບໍ່ລວມຄ່າທຳນຽມ',th:'ค่าส่งจริงไม่รวมค่าธรรมเนียม',en:'Actual freight excluding fees'})" />
          <NumericField :suffix="shipmentOrder?.currency || 'LAK'" :step="shipmentOrder?.currency==='LAK'?1:0.01" as-string v-model="shipment.fees"  min="0" :label="l({lo:'ຄ່າທຳນຽມລວມ COD ບໍ່ລວມຕີກັບ',th:'ค่าธรรมเนียมรวม COD ไม่รวมตีกลับ',en:'All fees including COD, excluding returns'})" />
          <NumericField :suffix="shipmentOrder?.currency || 'LAK'" :step="shipmentOrder?.currency==='LAK'?1:0.01" as-string v-model="shipment.returnFee"  min="0" :label="l({lo:'ຄ່າຕີກັບຈິງ (ຖ້າຮູ້)',th:'ค่าตีกลับจริง (ถ้าทราบ)',en:'Actual return fee (if known)'})" />
          <div v-if="shipmentOrder?.isCod && shipment.actualShipping!=='' && shipment.fees!=='' && Number.isFinite(Number(shipment.actualShipping)) && Number.isFinite(Number(shipment.fees)) && Number(shipment.actualShipping)>=0 && Number(shipment.fees)>=0" class="order-summary-box mb-3" aria-live="polite">
            <div class="summary-line"><span>{{l({lo:'ຍອດ COD ທີ່ຕ້ອງເກັບ',th:'ยอด COD ที่ต้องเก็บ',en:'COD to collect'})}}</span><strong>{{formatMoney(shipmentOrder.codAmount||0,shipmentOrder.currency)}}</strong></div>
            <div class="summary-line"><span>{{l({lo:'ຫັກຄ່າສົ່ງ ແລະ ທຳນຽມ',th:'หักค่าส่งและค่าธรรมเนียม',en:'Less freight and fees'})}}</span><strong>− {{formatMoney(Number(shipment.actualShipping)+Number(shipment.fees),shipmentOrder.currency)}}</strong></div>
            <div class="summary-line total-highlight"><span>{{l({lo:'ເຫຼືອຫຼັງຫັກຄ່າຂົນສົ່ງ',th:'เหลือหลังหักค่าขนส่ง',en:'Net after shipping costs'})}}</span><strong>{{formatMoney((shipmentOrder.codAmount||0)-Number(shipment.actualShipping)-Number(shipment.fees),shipmentOrder.currency)}}</strong></div>
            <small>{{l({lo:'ບໍ່ແມ່ນຍອດໂອນຈິງຈາກຂົນສົ່ງ; ກວດກັບລາຍການໂອນເງິນ.',th:'ไม่ใช่ยอดโอนจริงจากขนส่ง โปรดเทียบรายการโอน',en:'Not a verified carrier payout; reconcile against the remittance.'})}}</small>
          </div>
          <v-select v-if="shipment.codTransferStatus" v-model="shipment.codTransferStatus" :readonly="Number(shipmentOrder?.codRecordedGrossLak||0)>0" :items="['pending','partial','settled','transferred']" :label="l({lo:'ການໂອນ COD',th:'การโอน COD',en:'COD transfer'})" />
          </section>
          <v-textarea
            v-model="statusForm.notes"
            :label="l({ lo: 'ໝາຍເຫດ', th: 'หมายเหตุ', en: 'Notes' })"
            rows="2"
            density="compact"
            variant="outlined"
          />
          <p v-if="noticeType==='error' && notice" role="alert">{{notice}}</p>
        </v-card-text>

        <v-card-actions class="dialog-actions">
          <v-btn variant="text" :disabled="updatingStatus||carrierBusy" @click="statusDialog = false">
            {{ l({ lo: 'ຍົກເລີກ', th: 'ยกเลิก', en: 'Cancel' }) }}
          </v-btn>
          <v-spacer/>
          <v-btn
            color="primary"
            :loading="updatingStatus"
            :disabled="carrierBusy||cancelPanel" @click="saveStatusUpdate"
          >
            {{ l({ lo: 'ບັນທຶກ', th: 'บันทึก', en: 'Save' }) }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </AppEditorDialog>

    <!-- Packdee Packing Label Print Modal -->
    <v-dialog v-model="waybillDialog" max-width="580" scrollable>
      <v-card v-if="waybillOrder" class="dialog-card waybill-modal-card">
        <v-card-title class="dialog-header no-print">
          <div class="d-flex align-center gap-2">
            <v-icon icon="mdi-package-variant-closed" size="24"/>
            <div>
              <h3 class="mb-0 text-subtitle-1 font-weight-bold">
                {{ l({ lo: 'ຂໍ້ມູນຜູ້ສົ່ງ', th: 'ใบติดพัสดุ Packdee', en: 'Packdee Packing Label' }) }}
              </h3>
              <small class="text-muted">#{{ waybillOrder.orderNumber }} · {{ waybillOrder.deliveryCourier || '—' }}</small>
            </div>
          </div>
        </v-card-title>

        <!-- Sender Shop Customizer Toolbar (no-print) -->
        <div class="sender-customizer-toolbar no-print">
          <div class="d-flex align-center justify-space-between mb-2">
            <span class="d-inline-flex align-center gap-1 text-caption font-weight-bold text-grey-darken-3">
              <v-icon icon="mdi-storefront" size="16" color="primary"/>
              {{ l({ lo: 'ຂໍ້ມູນຮ້ານຄ້າ', th: 'ข้อมูลร้านค้าผู้ส่ง (ปรับเปลี่ยนได้ทันทีก่อนพิมพ์):', en: 'Sender Shop Information (Editable):' }) }}
            </span>
            <div class="d-flex align-center gap-1">
              <v-chip v-if="senderSavedNotice" size="x-small" color="success" variant="flat" prepend-icon="mdi-check">
                {{ l({ lo: 'ບັນທຶກແລ້ວ', th: 'บันทึกแล้ว', en: 'Saved' }) }}
              </v-chip>
              <v-btn size="x-small" variant="tonal" color="primary" prepend-icon="mdi-content-save-outline" @click="saveSenderAsDefault">
                {{ l({ lo: 'ຈື່ເປັນຄ່າເລີ່ມຕົ້ນ', th: 'จำค่านี้ไว้', en: 'Save as Default' }) }}
              </v-btn>
            </div>
          </div>
          <div class="sender-customizer-inputs">
            <v-text-field
              v-model="senderShopName"
              :label="l({ lo: 'ຊື່ຮ້ານຄ້າ', th: 'ชื่อร้านค้า (Shop Name) *', en: 'Shop Name *' })"
              density="compact"
              variant="outlined"
              hide-details
              prepend-inner-icon="mdi-store"
              class="sender-input"
            />
            <v-text-field
              v-model="senderShopPhone"
              :label="l({ lo: 'ເບີໂທຮ້ານ', th: 'เบอร์โทรร้าน (Shop Tel) *', en: 'Shop Phone *' })"
              density="compact"
              variant="outlined"
              hide-details
              prepend-inner-icon="mdi-phone"
              class="sender-input"
            />
            <v-text-field
              v-model="senderShopAddress"
              :label="l({ lo: 'ທີ່ຢູ່ຮ້ານ', th: 'ที่อยู่ร้าน (Address)', en: 'Shop Address' })"
              density="compact"
              variant="outlined"
              hide-details
              prepend-inner-icon="mdi-map-marker"
              class="sender-input"
            />
          </div>
          <!-- Facebook Page 1-Click Quick Picks ("ຊື່ page ໃດອອກຊື່ນັ້ນ") -->
          <div v-if="pages.length > 0" class="sender-quick-picks mt-2 d-flex align-center gap-1 flex-wrap">
            <span class="text-caption text-medium-emphasis mr-1 font-weight-bold text-primary"> {{ l({ lo: 'ຊື່ຕາມ Page:', th: 'ชื่อตาม Page:', en: 'Facebook Page:' }) }}</span>
            <v-chip
              v-for="p in pages"
              :key="p.id"
              size="x-small"
              :variant="senderShopName === p.name ? 'flat' : 'outlined'"
              color="primary"
              class="font-weight-medium"
              @click="applyPageToSender(p)"
            >
              <v-icon icon="mdi-facebook" size="12" class="mr-1"/>
              {{ p.name }}
            </v-chip>
          </div>

          <div v-if="warehouses.length > 0" class="sender-quick-picks mt-2 d-flex align-center gap-1 flex-wrap">
            <span class="text-caption text-medium-emphasis mr-1">{{ l({ lo: 'ເລືອກຈາກສາງ/ຮ້ານ:', th: 'เลือกจากคลัง/ร้าน:', en: 'Pick from:' }) }}</span>
            <v-chip
              v-for="w in warehouses"
              :key="w.id"
              size="x-small"
              variant="outlined"
              :color="w.type === 'shop' ? 'purple' : 'default'"
              @click="applyWarehouseToSender(w)"
            >
              <v-icon :icon="w.type === 'shop' ? 'mdi-storefront' : 'mdi-warehouse'" size="12" class="mr-1"/>
              {{ w.name }}
            </v-chip>
          </div>
        </div>

        <v-card-actions class="dialog-actions no-print">
          <v-btn variant="text" @click="waybillDialog = false">
            {{ l({ lo: 'ປິດ', th: 'ปิด', en: 'Close' }) }}
          </v-btn>
          <v-spacer/>
          <v-btn color="primary" prepend-icon="mdi-file-pdf-box" @click="triggerPrint">
            {{ l({ lo: 'ຕໍ່ໄປ: PDF', th: 'ถัดไป: PDF', en: 'Continue to PDF' }) }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<style scoped>
.followup-chat{display:inline-flex;align-items:center;justify-content:center;min-height:40px;padding:6px 9px;border:1px solid #cfe0f5;border-radius:7px;color:#1858a6;background:#f2f7ff;font-size:12px;font-weight:600;text-decoration:none}.followup-toggle{display:flex;align-items:center;gap:7px;padding:8px 12px;min-height:44px;border:1px solid #e4c58e;border-radius:9px;background:#fff9ef;color:#845a11;font-size:13px;font-weight:600}.followup-toggle[aria-pressed="true"]{background:#ffedd1;border-color:#b77818}.followup-hint{font-size:12px;color:#78551c;line-height:1.5;margin:4px 0}.followup-badge{font-size:12px;font-weight:600;padding:3px 7px;border-radius:5px;color:#845a11;background:#fff1d7}.followup-badge[data-urgency="urgent7"],.followup-badge[data-urgency="returning"]{color:#8d281e;background:#fce5df}

.orders-page {
  padding-bottom: 40px;
  line-height: 1.5;
}
.orders-page * {
  line-height: inherit;
}
.page-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 24px;
  margin-bottom: 18px;
  padding: 24px;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
}
.page-head p {
  margin: 0 0 7px;
  color: var(--color-primary);
  font-size: 12px;
  font-weight: 800;
  letter-spacing: 0.04em;
}
.page-head h2 {
  margin: 0 0 7px;
  font-size: 24px;
  font-weight: 750;
  line-height: 1.35;
}
.page-head span {
  color: var(--color-text-secondary);
  font-size: 13px;
  line-height: 1.45;
}
.head-actions {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.stats-row {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 14px;
}
.stat-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 16px;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
}
.stat-icon-wrapper {
  width: 44px;
  height: 44px;
  border-radius: 12px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.bg-blue-light { background: var(--color-primary-soft); }
.bg-amber-light { background: var(--color-warning-soft); }
.bg-purple-light { background: var(--color-purple-soft); }
.bg-green-light { background: var(--color-success-soft); }
.stat-text {
  display: flex;
  flex-direction: column;
}
.stat-text small {
  font-size: 12px;
  color: var(--color-text-muted);
}
.stat-text strong {
  font-size: 18px;
  font-weight: 800;
  color: var(--color-text);
}
.text-amber { color: var(--color-warning) !important; }
.text-green { color: var(--color-success) !important; }

.orders-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.filter-tabs {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}
.tab-pill {
  padding: 7px 14px;
  border-radius: 20px;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  font-size: 12.5px;
  font-weight: 700;
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: all .15s ease;
}
.tab-pill:hover {
  background: var(--color-surface-variant);
  color: var(--color-text);
}
.tab-pill.active {
  background: var(--color-primary);
  color: var(--color-surface);
  border-color: var(--color-primary);
}

.search-filters {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.warehouse-select {
  height: 38px;
  border: 1px solid var(--color-border);
  border-radius: 20px;
  padding: 0 14px;
  font-size: 13px;
  background: var(--color-surface);
  color: var(--color-text);
  outline: none;
  cursor: pointer;
}
.search-box {
  position: relative;
  display: flex;
  align-items: center;
  max-width: 320px;
  width: 100%;
}
.search-box input {
  width: 100%;
  height: 38px;
  border: 1px solid var(--color-border);
  border-radius: 20px;
  padding: 0 32px 0 36px;
  font-size: 13px;
  background: var(--color-surface);
  color: var(--color-text);
  outline: none;
}
.search-box input:focus {
  border-color: var(--color-primary);
}
.search-box .search-icon {
  position: absolute;
  left: 12px;
  color: var(--color-text-muted);
  pointer-events: none;
}
.search-box .clear-btn {
  position: absolute;
  right: 10px;
  background: none;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
}

.order-cards-container {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.order-row-card {
  padding: 18px 20px;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
  display: flex;
  flex-direction: column;
  gap: 12px;
  transition: border-color .15s ease;
}
.order-row-card:hover {
  border-color: color-mix(in srgb, var(--color-primary) 35%, var(--color-border));
}

.order-header-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
  border-bottom: 1px solid var(--color-border);
  padding-bottom: 10px;
}
.order-id-group {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.order-number {
  font-size: 15px;
  font-weight: 800;
  color: var(--color-text);
}
.order-date {
  font-size: 12px;
  color: var(--color-text-muted);
}
.badge-capi {
  display: inline-flex;
  align-items: center;
  padding: 4px 10px;
  line-height: 1.4;
  background: var(--color-primary-soft);
  color: var(--color-facebook);
  border: 1px solid var(--color-info-border);
  border-radius: 10px;
  font-size: 12px;
  font-weight: 750;
}
.badge-page-tag {
  display: inline-flex;
  align-items: center;
  padding: 4px 10px;
  line-height: 1.4;
  background: var(--color-primary-soft);
  color: var(--color-primary-hover);
  border: 1px solid var(--color-info-border);
  border-radius: 10px;
  font-size: 12px;
  font-weight: 700;
}
.badge-wh-tag {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  background: var(--color-surface-variant);
  color: var(--color-text-secondary);
  border: 1px solid var(--color-border);
  border-radius: 10px;
  font-size: 12px;
  font-weight: 650;
}

.order-status-group {
  display: flex;
  align-items: center;
  gap: 8px;
}
.badge-status {
  padding: 3px 10px;
  border-radius: 12px;
  font-size: 12px;
  font-weight: 750;
}
.status-paid { background: var(--color-success-soft); color: var(--color-success); border: 1px solid var(--color-success-border); }
.status-unpaid { background: var(--color-warning-soft); color: var(--color-warning); border: 1px solid var(--color-warning-border); }
.status-refunded { background: var(--color-purple-soft); color: #7e22ce; border: 1px solid #e9d5ff; }

.badge-fulfillment {
  padding: 3px 10px;
  border-radius: 12px;
  font-size: 12px;
  font-weight: 750;
}
.fulfill-pending { background: var(--color-surface-soft); color: var(--color-text-secondary); border: 1px solid var(--color-border-strong); }
.fulfill-shipping { background: var(--color-primary-soft); color: var(--color-primary); border: 1px solid var(--color-info-border); }
.fulfill-delivered { background: var(--color-success-soft); color: var(--color-success); border: 1px solid var(--color-success-border); }
.fulfill-cancelled { background: var(--color-error-soft); color: var(--color-error); border: 1px solid var(--color-error-border); }

.order-content-grid {
  display: grid;
  grid-template-columns: 2fr 2.5fr 1.5fr 1.8fr;
  gap: 16px;
  align-items: center;
}
.order-col {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.customer-name-row, .customer-contact-row, .customer-address-row {
  display: flex;
  align-items: center;
  font-size: 12.5px;
}
.customer-name-row strong {
  font-size: 14px;
  color: var(--color-text);
}
.customer-contact-row a {
  color: var(--color-primary);
  text-decoration: none;
  font-weight: 600;
}
.customer-address-row {
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.45;
}

.items-summary-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.item-summary-line {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
}
.item-qty {
  font-weight: 800;
  color: var(--color-primary);
  font-size: 12px;
  background: var(--color-primary-soft);
  padding: 1px 5px;
  border-radius: 6px;
}
.item-name {
  flex: 1;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  color: var(--color-text);
}
.item-price {
  font-weight: 600;
  color: var(--color-text-secondary);
  font-size: 12px;
}

.courier-badge {
  display: inline-flex;
  align-items: center;
  font-size: 12px;
  font-weight: 650;
  color: var(--color-text-secondary);
}
.tracking-pill {
  font-size: 12px;
  background: var(--color-background);
  padding: 2px 8px;
  border-radius: 8px;
  border: 1px solid var(--color-border);
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-top: 2px;
}

.total-col {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 8px;
}
.total-display {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
}
.total-display small {
  font-size: 12px;
  color: var(--color-text-muted);
}
.total-display strong {
  font-size: 16px;
  font-weight: 850;
  color: var(--color-text);
}

.action-buttons {
  display: flex;
  gap: 6px;
}
.action-btn {
  display: inline-flex;
  align-items: center;
  padding: 5px 10px;
  border-radius: 8px;
  border: 1px solid var(--color-border);
  background: var(--color-surface);
  font-size: 12px;
  font-weight: 700;
  cursor: pointer;
  transition: all .15s ease;
}
.receipt-btn:hover {
  background: var(--color-primary-soft);
  color: var(--color-primary);
  border-color: var(--color-primary);
}
.status-btn:hover {
  background: var(--color-surface-variant);
  color: var(--color-text);
}

.form-section-title {
  display: flex;
  align-items: center;
  font-size: 13px;
  font-weight: 800;
  color: var(--color-primary);
  margin: 12px 0 8px;
}
.fields-row-2 {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}
.fields-row-3 {
  display: grid;
  grid-template-columns: 1fr 1fr 1fr;
  gap: 10px;
}

.product-picker-row {
  display: flex;
  gap: 8px;
  align-items: center;
}
.flex-1 { flex: 1; }

.order-items-table {
  border: 1px solid var(--color-border);
  border-radius: 12px;
  overflow: hidden;
  background: var(--color-surface-variant);
}
.order-item-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  border-bottom: 1px solid var(--color-border);
  background: var(--color-surface);
}
.order-item-row:last-child {
  border-bottom: none;
}
.item-pic {
  width: 36px;
  height: 36px;
  border-radius: 8px;
  background-color: var(--color-surface-variant);
  background-size: cover;
  background-position: center;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--color-border);
  flex-shrink: 0;
}
.item-info {
  flex: 1;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.item-info strong {
  font-size: 12.5px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.item-qty-input {
  display: flex;
  align-items: center;
  border: 1px solid var(--color-border);
  border-radius: 8px;
  overflow: hidden;
}
.qty-btn {
  width: 26px;
  height: 26px;
  border: none;
  background: var(--color-surface-variant);
  cursor: pointer;
  font-weight: 800;
}
.qty-num {
  width: 34px;
  text-align: center;
  border: none;
  outline: none;
  font-size: 12px;
  font-weight: 750;
}
.item-unit-price {
  display: flex;
  align-items: center;
  gap: 4px;
}
.price-input {
  width: 80px;
  height: 28px;
  border: 1px solid var(--color-border);
  border-radius: 6px;
  padding: 0 6px;
  font-size: 12px;
  outline: none;
}
.item-total {
  min-width: 80px;
  text-align: right;
  font-size: 12.5px;
}
.del-btn {
  background: none;
  border: none;
  color: var(--color-error);
  cursor: pointer;
  padding: 4px;
}

.order-summary-box {
  padding: 14px;
  background: var(--color-background);
  border: 1px solid var(--color-border);
  border-radius: 12px;
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.summary-line {
  display: flex;
  justify-content: space-between;
  font-size: 12.5px;
}
.total-highlight {
  border-top: 1px dashed var(--color-border);
  padding-top: 8px;
  margin-top: 4px;
  font-size: 14px;
}
.total-price {
  color: var(--color-primary);
  font-size: 16px;
  font-weight: 850;
}

.receipt-card {
  padding: 16px;
}
.receipt-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  border-bottom: 1px solid var(--color-border);
  padding-bottom: 12px;
}
.receipt-title-box {
  display: flex;
  align-items: center;
}
.receipt-order-no {
  font-size: 14px;
  font-weight: 800;
  color: var(--color-primary);
}
.receipt-meta {
  display: flex;
  justify-content: space-between;
  margin: 12px 0;
  font-size: 12px;
  color: var(--color-text-secondary);
}
.receipt-customer {
  padding: 10px;
  background: var(--color-surface-variant);
  border-radius: 10px;
  font-size: 12.5px;
  margin-bottom: 12px;
}
.receipt-customer p {
  margin: 2px 0;
}
.receipt-items-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  border-top: 1px dashed var(--color-border);
  border-bottom: 1px dashed var(--color-border);
  padding: 10px 0;
  margin-bottom: 12px;
}
.receipt-item-row {
  display: flex;
  justify-content: space-between;
  font-size: 12.5px;
}
.receipt-calculations {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12.5px;
  margin-bottom: 14px;
}
.rc-line {
  display: flex;
  justify-content: space-between;
}
.rc-total {
  border-top: 1px solid var(--color-border);
  padding-top: 6px;
  margin-top: 4px;
  font-size: 14px;
}
.receipt-badges {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 48px 24px;
  text-align: center;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
}
.empty-icon-circle {
  width: 64px;
  height: 64px;
  border-radius: 20px;
  background: var(--color-primary-soft);
  display: flex;
  align-items: center;
  justify-content: center;
  margin-bottom: 16px;
}
.empty-state h2 {
  font-size: 18px;
  font-weight: 750;
  margin-bottom: 8px;
}
.empty-state p {
  color: var(--color-text-secondary);
  font-size: 13px;
  max-width: 440px;
  margin-bottom: 20px;
}

@media (max-width: 960px) {
  .order-content-grid {
    grid-template-columns: 1fr 1fr;
    gap: 12px;
  }
  .stats-row {
    grid-template-columns: repeat(2, 1fr);
  }
}

@media (max-width: 640px) {
  .page-head {
    display: flex;
    flex-direction: column;
    padding: 18px;
    gap: 16px;
  }
  .head-actions {
    width: 100%;
    display: grid;
    grid-template-columns: 1fr;
  }
  .stats-row {
    grid-template-columns: 1fr;
    gap: 8px;
  }
  .order-content-grid {
    grid-template-columns: 1fr;
    gap: 10px;
  }
  .total-col {
    align-items: stretch;
  }
  .total-display {
    align-items: flex-start;
  }
  .action-buttons {
    width: 100%;
    display: grid;
    grid-template-columns: 1fr 1fr;
    gap: 8px;
  }
  .action-buttons .waybill-btn {
    grid-column: 1 / -1;
    min-height: 44px;
    font-size: 13.5px;
    font-weight: 750;
    justify-content: center;
    background: var(--color-error-soft);
    color: #d9251d;
    border-color: var(--color-error-border);
  }
  .action-buttons .receipt-btn,
  .action-buttons .status-btn {
    min-height: 40px;
    font-size: 12.5px;
    justify-content: center;
  }
  .orders-toolbar {
    flex-direction: column;
    align-items: stretch;
    gap: 10px;
  }
  .filter-tabs {
    flex-wrap: nowrap;
    overflow-x: auto;
    -webkit-overflow-scrolling: touch;
    scrollbar-width: none;
    padding-bottom: 4px;
    width: 100%;
  }
  .filter-tabs::-webkit-scrollbar {
    display: none;
  }
  .tab-pill {
    flex-shrink: 0;
    white-space: nowrap;
    padding: 6px 12px;
    font-size: 12px;
  }
  .search-filters {
    flex-direction: column;
    align-items: stretch;
  }
  .search-box {
    max-width: 100%;
  }
  .fields-row-2, .fields-row-3 {
    grid-template-columns: 1fr;
  }
}

.variant-select-box {
  background: var(--color-background);
  border: 1px dashed var(--color-border);
  border-radius: 8px;
  padding: 8px;
}
.variant-tag-pill {
  font-size: 12px;
  font-weight: 700;
  padding: 1px 6px;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
}
.tag-color {
  background: var(--color-error-soft);
  color: var(--color-error);
  border: 1px solid var(--color-error-soft);
}
.tag-size {
  background: var(--color-success-soft);
  color: var(--color-success);
  border: 1px solid var(--color-success-soft);
}

/* ===================================================
   ANOUSITH EXPRESS WAYBILL STYLES & PRINT LAYOUT
   =================================================== */

.anousith-badge-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  background: #ffd200;
  color: #d9251d;
  font-weight: 900;
  font-size: 14px;
  border-radius: 8px;
  border: 2px solid #d9251d;
  letter-spacing: -0.5px;
}

.waybill-modal-card {
  background: var(--color-background);
}

.sender-customizer-toolbar {
  padding: 12px 16px;
  background: var(--color-background);
  border-bottom: 1px solid var(--color-border);
}

.sender-customizer-inputs {
  display: grid;
  grid-template-columns: 1fr 1fr 1.2fr;
  gap: 8px;
}

@media (max-width: 600px) {
  .sender-customizer-inputs {
    grid-template-columns: 1fr;
  }
}

.queue-tools,.queue-line{display:grid;gap:12px;align-items:center;grid-template-columns:minmax(0,2fr) 1fr 1fr}
.queue-tools{margin-top:16px;grid-template-columns:minmax(0,2fr) repeat(3,minmax(0,1fr))}
.queue-tools :is(input,select){min-width:0;width:100%;padding:10px;border-radius:10px;background:white;border:1px solid #dce3ee;font-size:16px}
.queue-count,.queue-actions{display:flex;align-items:center;gap:8px}
.queue-count{font-size:13px;color:#52627b}
.queue-count span{margin-right:auto}
.queue-count button,.queue-actions button{min-height:44px;min-width:44px;padding:8px;color:#2459a5;font-weight:600}
.queue{border:1px solid #dce3ee;border-radius:12px;background:white;color:#18243a}
.queue-line{grid-template-columns:minmax(0,1.4fr) minmax(0,1fr) minmax(0,1fr) auto;padding:12px 16px;font-size:14px;overflow-wrap:anywhere}
.queue-line+.queue-line{border-top:1px solid #e4e9f2}
.queue-line small{display:block;color:#52627b;font-size:13px;margin-top:4px}
.queue-customer{text-align:left;color:#2459a5}
.queue-stage{font-weight:650;color:#2459a5}
.queue-stage[data-state=delivered]{color:#107250}
.queue-stage:is([data-state=returned],[data-state=cancelled]){color:#a32536}
.queue-actions{justify-content:flex-end;gap:4px;flex-wrap:wrap}
.queue-actions button:first-child{background:#eaf1fc;border-radius:8px;padding-inline:10px}
@media(max-width:900px){
.queue-tools,.queue-line{grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}
.queue-tools input{grid-column:1/-1}
.queue-line{padding:12px}
.queue-line>div:nth-child(2){text-align:right}
.queue-actions{grid-column:1/-1;justify-content:start}
.queue-line>div:nth-child(3){grid-column:1/-1;display:flex;align-items:center;gap:12px;flex-wrap:wrap}
}

.orders-page{font-family:"Noto Sans Lao","Noto Sans Thai",system-ui,sans-serif;line-height:1.55}
.orders-page :deep(.packdee-page-header){margin-bottom:0;gap:8px}
.orders-page :deep(.packdee-page-title){flex:1 1 auto}
.orders-page :deep(.v-btn),.receipt-card :deep(.v-btn),.dialog-card :deep(.v-btn){min-height:44px;text-transform:none;letter-spacing:normal}
.order-links{display:flex;flex-wrap:wrap;align-items:center;gap:0 16px;justify-content:space-between;margin:4px 0 8px}
.order-links a{display:flex;align-items:center;gap:8px;min-height:44px;color:#2256a0;text-decoration:none;font-size:14px;font-weight:600}
.order-links .connected{color:#107250}
.queue-stage{display:inline-flex;align-items:center;gap:8px}
.queue-stage::before{content:"";width:7px;height:7px;background:currentColor;border-radius:50%}
.queue-line:focus-within{background:#f4f8ff}
.queue-line button:active,.queue-count button:active,.order-links a:active{background:#dceaff;border-radius:8px}
.queue-line button:focus-visible,.queue-tools input:focus-visible{outline:2px solid #2459a5;outline-offset:2px}
.queue-customer{min-height:44px}
.receipt-header,.receipt-actions{flex-wrap:wrap;gap:8px}
.receipt-order-no{overflow-wrap:anywhere;white-space:normal}
@media(prefers-reduced-motion:no-preference){.queue-line,.queue-line button,.order-links a{transition:background-color .14s}.queue-actions button:active{transform:scale(.98)}}
@media(prefers-reduced-motion:reduce){.orders-page *,.dialog-card *,.receipt-card *{transition:none!important;animation:none!important}}
.work-lanes{display:flex;gap:16px;overflow:auto;scrollbar-width:thin;max-width:100%;border-bottom:1px solid #d7e1ed;margin-block:12px}
.work-lanes button{flex:none;padding:8px 2px;min-height:48px;border-bottom:3px solid transparent;color:#51647b;font-size:14px;font-weight:600}
.work-lanes button[aria-pressed=true]{border-color:#1968c6;color:#1555a3}
.work-lanes button:focus-visible{outline:2px solid #175fb8;outline-offset:-2px}
.queue-empty{padding:32px 16px;text-align:center;color:#536780;background:white}
.detail-route,.order-source{display:grid;gap:6px;overflow-wrap:anywhere;font-size:14px}
.detail-route strong{font-size:16px}
.detail-route button,.order-source summary{color:#195cae;min-height:44px;cursor:pointer;font-weight:600;text-align:left;line-height:1.6;padding-block:10px}
.order-source{display:block;border-block:1px solid #dbe4ef;margin:8px 0 16px;color:#52647b}
.receipt-card,.order-editor{font-family:"Noto Sans Lao","Noto Sans Thai",system-ui,sans-serif;background:white;color:#203956;max-height:100dvh}
.receipt-card{padding:0}.receipt-header{padding:12px 16px;justify-content:start;white-space:normal}.receipt-header h3{font-size:17px}
.receipt-meta{flex-wrap:wrap;gap:12px}.receipt-customer{background:#f3f7fc;padding:12px 16px;font-size:15px}
.step-progress{font-size:13px;color:#52677d;font-weight:650;margin:0 0 12px}.order-step-summary{display:flex;align-items:flex-start;justify-content:space-between;gap:12px;padding:12px;border:1px solid #dce5ef;border-radius:10px;margin-bottom:14px}.order-step-summary small{display:block;overflow-wrap:anywhere}.order-step-summary button{min-height:44px;color:#165bb3;white-space:nowrap}.receipt-body,.order-editor .dialog-body{min-height:0;overflow:auto;padding:16px!important;scroll-padding-block:24px}
.receipt-actions,.order-editor .dialog-actions{padding:8px 16px calc(8px + env(safe-area-inset-bottom));border-top:1px solid #dce5ef;background:white}
.receipt-actions :deep(.v-btn){font-size:13px;white-space:normal;max-width:100%}
.receipt-evidence{margin:12px 0;padding:12px;border:1px solid var(--color-border-subtle,#dce5ef);border-radius:10px;background:#f8fafd}
.receipt-evidence h4{font-size:14px;margin:0 0 8px}.receipt-evidence dl{display:grid;gap:7px;margin:0}.receipt-evidence dl div{display:flex;justify-content:space-between;align-items:baseline;gap:12px;font-size:13px}.receipt-evidence dt{min-width:0;color:#51647b;overflow-wrap:anywhere}.receipt-evidence dd{flex:none;font-variant-numeric:tabular-nums;font-weight:650;white-space:nowrap;margin:0}.receipt-evidence .destination-estimate{border-top:1px solid #dce5ef;padding-top:8px;color:#1555a3}.destination-estimate dt{color:#1555a3;font-weight:650}.receipt-costs{border-top:1px solid #dce5ef;margin-top:10px}.receipt-costs summary{padding:8px 0;min-height:44px;color:#195cae;font-size:13px;font-weight:600;cursor:pointer}
.edit-summary{font-size:15px;color:#274766;overflow-wrap:anywhere;margin-bottom:12px}
.order-editor section p{font-size:14px;color:#50627a;line-height:1.6;margin:4px 0 12px}
.order-editor [role=alert]{color:#a12635}.order-editor :deep(.v-field){min-height:46px}
.order-editor :deep(input),.order-editor :deep(textarea){font-size:16px}
.order-editor a{display:inline-flex;min-height:44px;padding-block:10px;color:#16559d}
.queue-actions button:last-of-type{margin-left:auto}
.queue-line strong{font-variant-numeric:tabular-nums}
@media(max-width:600px){.queue-actions{gap:2px}.queue-actions button{padding:6px;font-size:13px}.receipt-actions{gap:0}.receipt-actions :deep(.v-btn){padding-inline:6px}.queue-tools{grid-template-columns:repeat(2,minmax(0,1fr))}.queue-tools input,.queue-tools>:last-child{grid-column:1/-1}}
@media(prefers-reduced-motion:no-preference){.work-lanes button{transition:color .15s,border-color .15s}}
.order-source-filters{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:8px;margin:8px 0}.order-source-filters select{min-width:0;width:100%;min-height:44px;border:1px solid var(--color-border,#d9e1ea);border-radius:9px;background:white;color:#304966;padding:8px 10px;font-size:13px}.source-line{color:#426585!important;overflow-wrap:anywhere}@media(max-width:639px){.order-source-filters{grid-template-columns:repeat(2,minmax(0,1fr))}}
/* Mobile-first order list: high-frequency controls stay visible; detailed
   filtering expands inline, never a bottom sheet or hidden navigation. */
.orders-page .work-lanes{gap:6px;padding-bottom:8px}
.orders-page .work-lanes button{appearance:none;border:1px solid transparent;border-radius:8px;background:#edf2f7;padding:8px 12px;min-height:44px;white-space:nowrap}
.orders-page .work-lanes button[aria-pressed=true]{border-color:#adcff8;background:#e7f1ff;color:#174c96}
.orders-page .compact-order-tools{display:grid;grid-template-columns:minmax(0,2fr) minmax(0,1fr) minmax(150px,.65fr);gap:8px;margin-top:8px}
.compact-order-tools :is(input,select){min-height:44px;min-width:0;font-size:14px}
.order-filter-toggle{appearance:none;border:1px solid #dce3ee;background:#fff;color:#384960;display:flex;align-items:center;justify-content:center;gap:6px;border-radius:9px;padding:8px 10px;min-height:44px;font-size:14px;min-width:0}
.order-filter-toggle[aria-expanded=true]{color:#174d9b;background:#edf4ff;border-color:#8eafe0}
.order-filter-toggle strong{padding:2px 6px;background:#dceaff;color:#194b8a;border-radius:5px;font-size:12px}
.order-filter-toggle:focus-visible{outline:2px solid #2459a5;outline-offset:2px}
.order-extra-filters{background:#fff;border:1px solid #dce3ee;border-radius:10px;margin-top:8px;padding:10px}
.orders-page .order-source-filters,.order-detail-filters{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px;margin:0}
.order-detail-filters{margin-top:8px}
.orders-page .queue-count button,.orders-page .queue-actions button{appearance:none;border:0;background:transparent;border-radius:8px}
.orders-page .queue-actions button:first-child{background:#eaf1fc}
.orders-page .queue-customer{appearance:none;display:block;border:0;background:transparent;min-width:0;padding:0;text-align:left;color:#2459a5}
.orders-page .queue-customer:hover strong{text-decoration:underline;text-underline-offset:3px}
.queue-mobile-stage{display:none}
@media(max-width:650px){
 .orders-page .compact-order-tools{grid-template-columns:minmax(0,1fr) minmax(0,1fr)}
 .orders-page .compact-order-tools input{grid-column:1/-1}
 .orders-page .compact-order-tools>:last-child{grid-column:auto}
 .orders-page .order-source-filters,.order-detail-filters{grid-template-columns:repeat(2,minmax(0,1fr))}
 .order-extra-filters :is(select,.filter-trigger){font-size:13px}
 .orders-page .queue-mobile-stage{display:inline-flex;gap:5px;margin-top:5px;font-size:12px;line-height:1.5;padding:4px 6px;border-radius:6px;background:#e9f1ff;color:#194b8a;max-width:100%}
 .orders-page .queue-mobile-stage[data-state=delivered]{color:#17663b;background:#e1f5e9}
 .orders-page .queue-mobile-stage:is([data-state=returned],[data-state=cancelled]){color:#a02f2b;background:#fee8e7}
 .orders-page .queue-desktop-stage{display:none}
 .orders-page .queue-line{gap:8px}
 .orders-page .queue-customer small{font-size:12px;line-height:1.55}
 .orders-page .queue-order-id{display:block;max-width:100%;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
 .orders-page .queue-customer .source-line{display:block;line-height:1.5}
 .orders-page .queue-actions{padding-top:2px}
 .orders-page .queue-line>div:nth-child(3){gap:6px;font-size:13px;border-top:1px solid #edf0f4;padding-top:10px}
}
.queue-column-head{display:grid;grid-template-columns:minmax(0,1.4fr) minmax(0,1fr) minmax(0,1fr) auto;gap:12px;padding:12px 16px;border-bottom:1px solid var(--color-border-subtle);color:var(--color-text-secondary);font-size:12px;font-weight:600;background:var(--color-surface-soft);border-radius:12px 12px 0 0}
.queue-evidence summary{font-size:12px;color:var(--color-text-secondary);cursor:pointer;min-height:44px;padding:10px 0}
.queue-evidence small{display:block}
.bill-notice-status{font-size:13px;line-height:1.6;font-weight:600;color:var(--color-text-secondary);overflow-wrap:anywhere}
.bill-notice-status[data-tone="success"]{color:#107250}
.bill-notice-status[data-tone="warning"]{color:#914b12}
.detail-route .bill-notice-status{font-weight:600}
.detail-route>a{display:inline-flex;align-items:center;min-height:44px;align-self:flex-start;text-decoration:underline;text-underline-offset:3px}

@media(max-width:650px){.queue-column-head{display:none}}
.receipt-paper-head{display:flex;justify-content:space-between;gap:10px;align-items:baseline;font-size:14px;padding-bottom:12px;border-bottom:1px dashed var(--color-border)}.receipt-paper-head strong{font-size:17px}.receipt-paper-head span{color:var(--color-text-secondary);font-size:12px}.receipt-paper-route{display:grid;grid-template-columns:1fr 20px 1fr;text-align:center;align-items:center;gap:8px;padding:12px 0;border-bottom:1px dashed var(--color-border)}.receipt-paper-route>div,.receipt-paper-people>div{display:grid;gap:3px;min-width:0;overflow-wrap:anywhere}.receipt-paper-route small,.receipt-paper-people small{font-size:12px;color:var(--color-text-secondary)}.receipt-paper-route strong,.receipt-paper-people strong{font-size:14px}.receipt-paper-people{display:grid;grid-template-columns:1fr 1fr;gap:12px;padding:12px 0;border-bottom:1px dashed var(--color-border)}.receipt-paper-people>div+div{border-left:1px solid var(--color-border);padding-left:12px}.receipt-paper-address{font-size:13px;padding:8px 0;color:var(--color-text-secondary)}.receipt-paper-status{display:grid;gap:4px;padding:12px 0;border-top:1px dashed var(--color-border)}.receipt-paper-status span{font-size:13px;color:var(--color-text-secondary)}.receipt-body .receipt-evidence,.receipt-body .receipt-calculations,.receipt-body .receipt-items-list{background:transparent;border-radius:0;box-shadow:none;border:0;border-top:1px dashed var(--color-border);padding:10px 0;margin:8px 0}.receipt-body .order-source{margin:4px 0;border-block:0;border-top:1px dashed var(--color-border)}
.bills-view .order-links{margin-block:4px 8px;display:flex;gap:10px;flex-wrap:wrap;align-items:center}.bills-view .order-links>a{flex:0 0 auto;min-height:44px;padding-block:4px}
.orders-page .queue .print-mode{padding:6px 12px;border-bottom:1px solid var(--color-border-subtle)}.orders-page .print-mode button:last-child{background:var(--color-primary);color:white;margin-left:auto}.orders-page .print-mode button:disabled{opacity:.4}.orders-page .queue-customer{color:var(--color-text)}.orders-page .queue-line .source-line{font-size:12px}.orders-page .queue-line .queue-actions button:last-of-type{min-width:44px}
@media(max-width:650px){.orders-page .queue-line{padding:12px;gap:6px}.orders-page .queue-line>div:nth-child(3){display:flex;gap:5px 8px;border-top:0;padding-top:0;align-items:baseline}.orders-page .queue-line small{margin-top:2px}.orders-page .queue-line>div:nth-child(3) small{font-size:12px}.orders-page .queue-actions{padding:0;min-height:44px}.orders-page .queue-mobile-stage{padding:2px 5px;margin-top:3px}}

.report-scope{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:8px 12px;background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:8px;min-width:0}
.report-scope div{display:grid;gap:2px;min-width:0;overflow-wrap:anywhere}.report-scope small{color:var(--color-text-secondary);font-size:12px}.report-scope strong{font-size:14px}.report-scope button{min-height:44px;color:var(--color-primary);font-size:13px;white-space:normal;text-align:right;font-weight:600}
</style>

<style>
#pos-receipt-print{position:fixed;top:0;left:0;z-index:100000;pointer-events:none;width:80mm;color:#000;background:#fff;padding:3mm;font:12px/1.5 var(--font-family,'Noto Sans Lao','Noto Sans Thai',system-ui,sans-serif);box-sizing:border-box;overflow-wrap:anywhere}
#pos-receipt-print h2,#pos-receipt-print h3,#pos-receipt-print p{margin:3px 0}
#pos-receipt-print h2,#pos-receipt-print h3{text-align:center}
#pos-receipt-print .pos-print-line,#pos-receipt-print .pos-print-total{display:flex;justify-content:space-between;gap:8px;padding:5px 0;border-bottom:1px dashed #999}
#pos-receipt-print .pos-print-line small{display:block}
#pos-receipt-print .pos-print-line>strong,#pos-receipt-print .pos-print-total>strong,#pos-receipt-print .pos-print-total>b:last-child{flex:none;white-space:nowrap;font-variant-numeric:tabular-nums}
#pos-receipt-print .pos-print-id{font-size:11px;overflow-wrap:anywhere}#pos-receipt-print .pos-print-payment{font-weight:700;margin-top:8px}
@media print{
 @page sales-receipt{size:auto;margin:3mm}
 body:has(#pos-receipt-print)>*:not(#pos-receipt-print){display:none!important}
 body:has(#pos-receipt-print) #pos-receipt-print,body:has(#pos-receipt-print) #pos-receipt-print *{visibility:visible!important}
 #pos-receipt-print{page:sales-receipt;display:block!important;width:74mm;max-width:100%;color:#000;background:#fff;padding:2mm;font-size:11px;line-height:1.5;overflow-wrap:anywhere}
 #pos-receipt-print h2,#pos-receipt-print h3,#pos-receipt-print p{margin:3px 0}
 #pos-receipt-print h2,#pos-receipt-print h3{text-align:center}
 .pos-print-line,.pos-print-total{display:flex;justify-content:space-between;gap:8px;padding:5px 0;border-bottom:1px dashed #999}
 .pos-print-line small{display:block}
}
.receipt-paper-head{display:flex;justify-content:space-between;gap:10px;align-items:baseline;font-size:14px;padding-bottom:12px;border-bottom:1px dashed var(--color-border)}.receipt-paper-head strong{font-size:17px}.receipt-paper-head span{color:var(--color-text-secondary);font-size:12px}.receipt-paper-route{display:grid;grid-template-columns:1fr 20px 1fr;text-align:center;align-items:center;gap:8px;padding:12px 0;border-bottom:1px dashed var(--color-border)}.receipt-paper-route>div,.receipt-paper-people>div{display:grid;gap:3px;min-width:0;overflow-wrap:anywhere}.receipt-paper-route small,.receipt-paper-people small{font-size:12px;color:var(--color-text-secondary)}.receipt-paper-route strong,.receipt-paper-people strong{font-size:14px}.receipt-paper-people{display:grid;grid-template-columns:1fr 1fr;gap:12px;padding:12px 0;border-bottom:1px dashed var(--color-border)}.receipt-paper-people>div+div{border-left:1px solid var(--color-border);padding-left:12px}.receipt-paper-address{font-size:13px;padding:8px 0;color:var(--color-text-secondary)}.receipt-paper-status{display:grid;gap:4px;padding:12px 0;border-top:1px dashed var(--color-border)}.receipt-paper-status span{font-size:13px;color:var(--color-text-secondary)}.receipt-body .receipt-evidence,.receipt-body .receipt-calculations,.receipt-body .receipt-items-list{background:transparent;border-radius:0;box-shadow:none;border:0;border-top:1px dashed var(--color-border);padding:10px 0;margin:8px 0}.receipt-body .order-source{margin:4px 0;border-block:0;border-top:1px dashed var(--color-border)}
.bills-view .order-links{margin-block:4px 8px;display:flex;gap:10px;flex-wrap:wrap;align-items:center}.bills-view .order-links>a{flex:0 0 auto;min-height:44px;padding-block:4px}
.orders-page .queue .print-mode{padding:6px 12px;border-bottom:1px solid var(--color-border-subtle)}.orders-page .print-mode button:last-child{background:var(--color-primary);color:white;margin-left:auto}.orders-page .print-mode button:disabled{opacity:.4}.orders-page .queue-customer{color:var(--color-text)}.orders-page .queue-line .source-line{font-size:12px}.orders-page .queue-line .queue-actions button:last-of-type{min-width:44px}
@media(max-width:650px){.orders-page .queue-line{padding:12px;gap:6px}.orders-page .queue-line>div:nth-child(3){display:flex;gap:5px 8px;border-top:0;padding-top:0;align-items:baseline}.orders-page .queue-line small{margin-top:2px}.orders-page .queue-line>div:nth-child(3) small{font-size:12px}.orders-page .queue-actions{padding:0;min-height:44px}.orders-page .queue-mobile-stage{padding:2px 5px;margin-top:3px}}
</style>

<style scoped>
.dispatch-filter{display:flex;align-items:center;gap:8px;flex-wrap:wrap;margin:8px 0}.dispatch-filter label{display:flex;align-items:center;gap:8px;font-size:13px}.dispatch-filter input,.dispatch-filter button{min-height:44px;border:1px solid var(--color-border);border-radius:8px;padding:6px 9px;background:white;color:var(--color-text)}
</style>

<style scoped>
@media(max-width:600px){.orders-page .order-links a.connected{display:none}.orders-page .order-links{margin:0 0 4px;gap:6px}.orders-page .queue-count{min-height:40px}.orders-page .work-lanes{margin-block:8px 4px}.orders-page .dispatch-filter{margin:4px 0}}
</style>

<style scoped>
/* Packing staff need products, variants and carrier first; separate print mode
   is intentionally exclusive from the operational status buttons. */
.orders-page .compact-order-tools{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:8px;margin-top:6px}
.orders-page .compact-order-tools input{grid-column:auto;border-radius:10px;padding:8px 12px}
.orders-page .compact-order-tools input::placeholder{color:var(--color-text-secondary)}
.orders-page .order-source-filters{grid-template-columns:repeat(4,minmax(0,1fr))}
.orders-page .dispatch-filter button{background:transparent;border-color:transparent;color:var(--color-primary);font-weight:600}
.orders-page .queue-count button,.orders-page .queue-actions button,.print-selection-toolbar button,.queue-print-choice{user-select:none;-webkit-user-select:none;-webkit-touch-callout:none;touch-action:manipulation}
.orders-page .packing-queue{display:grid;gap:10px;background:transparent;border:0;border-radius:0;color:var(--color-text)}
.orders-page .packing-queue .queue-column-head,.orders-page .packing-queue .packing-card{grid-template-columns:minmax(0,1.5fr) minmax(0,1.1fr) minmax(0,1.1fr) minmax(0,.8fr) auto;gap:12px}
.orders-page .packing-queue .queue-column-head{background:transparent;padding:0 10px;border:0}
.orders-page .packing-queue .packing-card{background:var(--color-surface);border:1px solid var(--color-border);border-radius:12px;padding:14px;align-items:start;min-width:0}
.orders-page .packing-queue .packing-card.is-label-selected{border-color:var(--color-primary);background:var(--color-primary-softer)}
.queue-items,.queue-shipping,.queue-customer,.queue-total{min-width:0}
.queue-items-head{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:8px;margin-bottom:6px;min-width:0}
.queue-items-head .queue-stage{border-radius:6px;background:var(--color-primary-softer);padding:3px 7px;font-size:12px;line-height:1.5;gap:5px;flex:none}
.queue-items-head .queue-stage[data-state=delivered]{color:#17663b;background:#e1f5e9}
.queue-items-head .queue-stage:is([data-state=returned],[data-state=cancelled]){color:var(--color-error);background:var(--color-error-soft)}
.queue-items-head>small{margin:0;font-size:12px;white-space:nowrap}
.queue-product-list{list-style:none;padding:0;margin:0;display:grid;gap:8px}
.queue-product-list li{display:grid;grid-template-columns:minmax(0,1fr) auto;align-items:start;gap:10px;color:var(--color-text)}
.queue-product-list li+li{border-top:1px solid var(--color-border-subtle);padding-top:8px}
.queue-product-list strong{font-size:15px;line-height:1.5;overflow-wrap:anywhere;font-weight:650}
.queue-product-list small{margin:1px 0 0;font-size:12px;line-height:1.5;color:var(--color-text-secondary)}
.queue-product-qty{font-variant-numeric:tabular-nums;color:var(--color-text);font-size:16px;white-space:nowrap}
.orders-page .packing-card .queue-shipping{display:flex;gap:8px;flex-wrap:nowrap;align-items:flex-start;min-width:0}
.queue-shipping>.v-icon{color:var(--color-primary);margin-top:2px;flex:none}
.queue-shipping>div{min-width:0}
.queue-shipping strong{font-size:14px;font-weight:700;overflow-wrap:anywhere}
.queue-shipping small{font-size:12px;color:var(--color-text-secondary);margin-top:1px;overflow-wrap:anywhere}
.queue-carrier-number{display:flex;align-items:center;gap:5px;font-size:14px;font-weight:750;color:var(--color-primary);font-variant-numeric:tabular-nums;overflow-wrap:anywhere;margin-top:5px;min-width:0}
.queue-carrier-number span{min-width:0;overflow-wrap:anywhere}.queue-carrier-number .v-icon{flex:none}
.queue-shipping .queue-carrier-pending,.receipt-carrier-pending{color:#896313;font-size:12px;font-weight:600}
.receipt-identity{display:flex;flex-direction:column;min-width:0;gap:2px;white-space:normal}
.receipt-internal-ref{font-size:11px;font-weight:500;color:var(--color-text-secondary);overflow-wrap:anywhere}
.orders-page .packing-card .queue-customer{min-height:0;color:var(--color-text);font-size:13px;display:block;text-align:left;overflow:hidden}
.orders-page .packing-card .queue-customer strong{font-size:13px;line-height:1.45;font-weight:650}
.orders-page .packing-card .queue-customer small{font-size:12px;margin-top:2px;line-height:1.5;color:var(--color-text-secondary)}
.orders-page .packing-card .queue-total{text-align:right;font-size:14px;font-weight:650;white-space:normal}
.queue-total small{font-size:12px;margin-top:2px;color:var(--color-text-secondary);font-weight:500}
.orders-page .packing-card .queue-actions{align-self:end;display:flex;gap:4px;flex-wrap:wrap}
.orders-page .packing-card .queue-actions button:last-child{margin-left:auto;background:transparent}
.orders-page .packing-card .queue-actions button{min-height:44px;font-size:13px;padding:6px 9px}
.orders-page .packing-card .queue-actions button:first-child{background:var(--color-primary-softer);color:var(--color-primary)}
.orders-page .packing-card .queue-actions button:disabled{opacity:.48}
.print-selection-toolbar{background:var(--color-surface);border:1px solid var(--color-border);border-radius:12px;padding:10px 12px;margin:8px 0 10px;color:var(--color-text)}
.print-selection-heading,.print-selection-actions{display:flex;align-items:center;gap:8px;justify-content:space-between;flex-wrap:wrap}
.print-selection-heading strong{display:flex;align-items:center;gap:6px;color:var(--color-text);font-size:15px}
.print-selection-heading button,.print-selection-actions button{min-height:44px;color:var(--color-primary);font-weight:600;padding:4px 10px;border-radius:8px;background:transparent;border:0}
.print-selection-actions{border-top:1px solid var(--color-border-subtle);padding-top:4px;font-size:13px}
.print-selection-actions button.print-submit{background:var(--color-primary);color:white;margin-left:auto}
.print-selection-actions button:disabled{opacity:.45}
.queue-print-choice{display:flex;min-height:44px;align-items:center;justify-content:center;gap:10px;padding:8px 12px;border-radius:8px;background:var(--color-primary-softer);color:var(--color-primary);font-size:14px;font-weight:650;cursor:pointer}
.queue-print-choice input{width:20px;height:20px;accent-color:var(--color-primary);flex:none;cursor:pointer}
@media(max-width:900px){
 .orders-page .packing-queue .queue-column-head{display:none}
 .orders-page .packing-queue .packing-card{grid-template-columns:minmax(0,1fr) auto;gap:8px 12px;padding:12px;align-items:start}
 .orders-page .packing-card .queue-items,.orders-page .packing-card .queue-shipping,.orders-page .packing-card .queue-actions,.orders-page .packing-card .queue-print-choice{grid-column:1/-1}
 .orders-page .packing-card .queue-shipping{padding:8px 0;border-block:1px solid var(--color-border-subtle);gap:8px;align-items:flex-start}
 .orders-page .packing-card .queue-customer,.orders-page .packing-card .queue-total{grid-column:auto;text-align:left}
 .orders-page .packing-card .queue-total{text-align:right}
 .orders-page .packing-card .queue-customer .queue-order-id{display:none}.orders-page .packing-card .queue-customer .queue-order-id.primary-order-ref{display:block;white-space:normal;overflow-wrap:anywhere}
 .orders-page .packing-card .queue-customer .source-line{white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
 .orders-page .packing-card .queue-actions{justify-content:flex-start;border-top:1px solid var(--color-border-subtle);padding-top:4px}
 .orders-page .order-source-filters{grid-template-columns:repeat(2,minmax(0,1fr))}
}
@media(max-width:650px){
 .orders-page .order-links{margin-block:0 4px;justify-content:space-between}
 .orders-page .order-links a{font-size:13px;gap:5px}
 .orders-page .work-lanes{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));border:0;gap:5px;padding:0;margin:8px 0 4px;overflow:visible}
 .orders-page .work-lanes button{font-size:12px;line-height:1.5;min-width:0;min-height:44px;white-space:normal;padding:5px 3px}
 .orders-page .dispatch-filter{gap:4px;margin:4px 0}
 .orders-page .dispatch-filter label{gap:6px;min-width:0;font-size:12px;flex:1;white-space:nowrap}
 .orders-page .dispatch-filter input{width:100%;min-width:0;padding:4px 6px;font-size:16px}
 .orders-page .dispatch-filter button{padding:4px 8px;font-size:13px;white-space:nowrap}
 .orders-page .compact-order-tools{grid-template-columns:minmax(0,1fr) auto;margin-top:4px;gap:6px}
 .orders-page .compact-order-tools input{font-size:16px;grid-column:auto;height:44px}
 .orders-page .order-filter-toggle{font-size:13px;padding:5px 8px;gap:3px}
 .orders-page .queue-count{min-height:44px}
 .orders-page .packing-card .queue-total strong{font-size:13px}
 .orders-page .packing-card .queue-shipping{grid-column:1/-1;display:flex;gap:8px;flex-wrap:nowrap;border-block:1px solid var(--color-border-subtle);padding:8px 0;text-align:left}
 .orders-page .packing-card .queue-shipping div{min-width:0;text-align:left}
}
</style>

<style scoped>
.queue-product-list li{grid-template-columns:44px minmax(0,1fr) auto;align-items:center;gap:10px}
.queue-product-image{width:44px;height:44px;display:grid;place-items:center;border-radius:8px;background:var(--color-surface-soft);color:var(--color-text-secondary);overflow:hidden;flex:none}
.queue-product-image :deep(.v-img){border-radius:8px;display:grid;place-items:center}
.queue-product-info{min-width:0}
.queue-variants{display:flex;flex-wrap:wrap;gap:4px;align-items:center;margin-top:3px}
.queue-variants span{font-size:12px;padding:2px 6px;background:var(--color-surface-soft);color:var(--color-text);font-weight:600;border-radius:5px;white-space:nowrap}
.queue-variants small{margin:0;color:var(--color-text-secondary);font-size:11px;white-space:nowrap}
.queue-product-qty{background:var(--color-primary-softer);color:var(--color-primary);min-width:40px;min-height:34px;border-radius:7px;display:grid;place-items:center;padding:4px 6px;font-variant-numeric:tabular-nums}
@media(max-width:900px){.orders-page .packing-card .packing-payment-slot{grid-column:1/-1;grid-row:3}.orders-page .packing-card .queue-customer{grid-column:1/-1;grid-row:4;display:flex;align-items:baseline;gap:3px 8px;flex-wrap:wrap}.orders-page .packing-card .queue-customer .source-line{max-width:100%;margin:0;white-space:normal}.orders-page .packing-card .queue-actions,.orders-page .packing-card .queue-print-choice{grid-row:5}.queue-product-list strong{line-height:1.4}.queue-product-info{min-width:0}}
</style>

<style scoped>
.receipt-body .receipt-packing-items{border:0;border-radius:10px;padding:12px;margin:8px 0 12px;background:var(--color-surface-soft)}
.receipt-packing-items h4,.receipt-payment-summary h4{display:flex;align-items:center;gap:6px;justify-content:flex-start;font-size:15px;font-weight:700;margin:0 0 8px;color:var(--color-text)}
.receipt-packing-items h4 small{margin-left:auto;color:var(--color-text-secondary);font-size:12px;font-weight:600}
.receipt-carrier-heading{display:flex;align-items:center;gap:8px;color:var(--color-primary);padding:8px 0 0}
.receipt-carrier-heading>div{min-width:0;display:grid;gap:2px}.receipt-carrier-heading strong{color:var(--color-text);font-size:16px;overflow-wrap:anywhere}.receipt-carrier-heading small{font-size:12px;color:var(--color-text-secondary)}
.receipt-payment-summary{padding:12px 0;border-bottom:1px solid var(--color-border-subtle)}
.receipt-paper-people>div{overflow-wrap:anywhere}
</style>

<style scoped>
.amend-item-line {display:grid;grid-template-columns:minmax(0,1fr) 64px 36px;align-items:center;gap:8px;padding:8px 0;border-bottom:1px solid rgba(var(--v-border-color),.16)}
.amend-item-line small{display:block}.amend-qty{width:100%;min-height:42px;text-align:center;border:1px solid rgba(var(--v-border-color),.25);border-radius:8px}
.recipient-edit { margin: 8px 0 16px; }
.recipient-edit-form {display:grid;gap:8px;padding:12px;border:1px solid rgba(var(--v-border-color),.18);border-radius:12px;}
</style>
