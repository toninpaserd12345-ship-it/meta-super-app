<script setup lang="ts">
import {openParcelLabels,closeParcelLabels,eligibleCarrierLabel,validCarrierTracking,carrierLabelPackingItems,type ParcelLabel} from '~/utils/parcel-label'
import { businessDateKey, formatBusinessDateTime } from "~/utils/business-time"
import {describeAnousithError} from "~/utils/anousith-error"
import {carrierAdoptionKey,restoreCarrierAdoption,freshAdoptionRejected,type PendingCarrierAdoption} from '~/utils/carrier-adoption-recovery'
import {checkoutErrorCode} from '~/utils/pos-recovery'
import {isBranchReceivedStatus,isBranchWaitingStatus,isCurrentCarrierBill,carrierParcelStatusKey,branchReceivedStates,type CarrierBill} from '~/utils/unified-bills'
import {carrierStatusLabels} from "~/utils/carrier-status"
import type {Order,ItemsResponse,Product,ProductVariant,Warehouse,ExternalOrderAdoption,ExternalOrderStockMode} from "~/types/automation"
definePageMeta({middleware:'auth'})
const {can,activeAccount,user}=useAuth()
const {l}=useLocale()
if(!can('orders:read')||!can('settings:update')) throw createError({statusCode:403})
type Parcel={
 _id?:string|number;requestedOnly?:boolean;statusOnly?:boolean;trackingId:string;itemName:string;receiverName:string;receiverPhone:string;itemStatus:string;isCod:number|string
 itemValueKIP:number|null;itemValueTHB:number|null;itemValueUSD:number|null;packagePrice:number|null
 isSummary:number|null;isBackward:number|null;charge_on_shop:number|null;linkedOrderId?:string;linkedOrderNumber?:string;billSource?:'packdee_booked'|'carrier_imported'|'linked_unknown'|'carrier_unlinked'|'carrier_replacement';parentTracking?:string;associationKind?:string;allocations?:CarrierBill['allocations']
 status_pay_by_bank?:string|null;billNumber?:string|number|null;realItemValueKIP?:number|null;invalidMonetaryFields?:boolean
 originReceiveDate?:string;sendCompleteDate?:string;originBranchId?:{branch_name:string};destBranchId?:{branch_name:string}
}
type Inbox={rows:Parcel[];fetchedAt?:string;partial?:boolean;warningCode?:string;from:string;through:string}
const linking=ref<Parcel>(),choices=shallowRef<Order[]>([]),linkOrder=ref(''),linkConfirm=ref(false),linkBusy=ref(false),linkError=ref('')
async function openLink(parcel:Parcel){
 const workspace=activeAccount.value?.id;if(!workspace||!can('orders:update')||adoptBusy.value||(parcel.requestedOnly||parcel.statusOnly)||!parcel.trackingId||carrierParcelStatusKey(parcel)==='COMPLETION_REVIEW')return
 closeAdopt()
 linking.value=parcel;linkOrder.value='';linkConfirm.value=false;linkError.value='';choices.value=[];linkBusy.value=true
 try{
  const o=await $fetch<ItemsResponse<Order>>('/api/proxy/api/v1/orders',{headers:{'X-Packdee-Workspace':workspace},retry:0})
  if(workspace!==activeAccount.value?.id||linking.value?.trackingId!==parcel.trackingId)return
  choices.value=(o.items||[]).filter(x=>x.deliveryCourier==='Anousith Express'&&(!x.deliveryTracking||x.deliveryTracking===parcel.trackingId)&&phone(x.customerPhone||'')===phone(parcel.receiverPhone||''))
 }catch{linkError.value='Unable to load matching orders.'}finally{linkBusy.value=false}
}
async function saveLink(){
 const workspace=activeAccount.value?.id;const p=linking.value
 if(!workspace||!p||!linkOrder.value||!linkConfirm.value||linkBusy.value||inbox.value?.partial)return
 linkBusy.value=true;linkError.value=''
 try{
  await $fetch('/api/proxy/api/v1/orders/'+linkOrder.value+'/anousith/link-external',{method:'POST',headers:{'X-Packdee-Workspace':workspace},body:{workspace,tracking:p.trackingId,confirm:true},retry:0})
  if(workspace!==activeAccount.value?.id)return
  linking.value=undefined;await load()
 }catch{linkError.value=l({lo:'ເຊື່ອມບໍ່ສຳເລັດ. ກວດຍອດ COD, ເບີໂທ, Tracking ແລະ Sync ຫຼ້າສຸດ.',th:'เชื่อมไม่สำเร็จ ตรวจ COD เบอร์โทร Tracking และซิงค์ล่าสุด',en:'Link not saved. Check COD, phone, tracking and last sync.'})}finally{linkBusy.value=false}
}
watch(()=>activeAccount.value?.id,()=>{linking.value=undefined;choices.value=[];linkOrder.value='';linkConfirm.value=false;linkBusy.value=false})
watch(linkOrder,()=>{linkConfirm.value=false})
const today=businessDateKey()
const billRoute=useRoute(),queryFrom=billRoute.query.from,queryThrough=billRoute.query.through
const validQueryDate=typeof queryFrom==='string'&&typeof queryThrough==='string'&&/^\d{4}-\d{2}-\d{2}$/.test(queryFrom)&&/^\d{4}-\d{2}-\d{2}$/.test(queryThrough)&&queryThrough<=today&&Date.parse(queryThrough)>=Date.parse(queryFrom)&&(Date.parse(queryThrough)-Date.parse(queryFrom))/86400000<=30
const from=ref(validQueryDate?queryFrom as string:today.slice(0,8)+'01'),through=ref(validQueryDate?queryThrough as string:today)
const inbox=shallowRef<Inbox>(),busy=ref(false),problem=ref(''),search=ref(typeof billRoute.query.tracking==='string'?billRoute.query.tracking:''),scope=ref('all'),billType=ref('all'),parcelState=ref('all'),lane=ref('all')
const page=ref(1),pageSize=ref(100)
let revision=0
const parcelKey=(p:Parcel)=>carrierParcelStatusKey(p)
const status=(p:Parcel)=>{
 const key=parcelKey(p)
 return carrierStatusLabels[key]?l(carrierStatusLabels[key]):key
}
const isReturn=(p:Parcel)=>p.isBackward===1||p.itemStatus.includes('BACKWARD')||p.itemStatus==='TRANSIT_TO_ORIGIN_BRANCH'||p.itemStatus==='RETURN_COMPLETED'
const rows=computed(()=>(inbox.value?.rows||[]).filter(isCurrentCarrierBill))
const workflowLanes=[
 {value:'all',label:{lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'}},
 {value:'requested',label:{lo:'ລໍສາຂາກົດຮັບ',th:'รอสาขารับ',en:'Awaiting branch'}},
 {value:'accepted',label:{lo:'ສາຂາໄດ້ຮັບແລ້ວ',th:'สาขารับแล้ว',en:'Branch accepted'}},
 {value:'delivered',label:{lo:'ບິນສົ່ງສຳເລັດ',th:'ส่งสำเร็จ',en:'Delivered'}},
 {value:'returned',label:{lo:'ພັດສະດຸຕີກັບ',th:'พัสดุตีกลับ',en:'Returns'}},
 {value:'review',label:{lo:'ລໍກວດ',th:'รอตรวจ',en:'Review'}},
] as const
const acceptedStates:readonly string[]=branchReceivedStates
const laneMatches=(p:Parcel,key:string)=>key==='all'||key==='requested'&&isBranchWaitingStatus(p.itemStatus)||key==='accepted'&&isBranchReceivedStatus(p.itemStatus)||key==='delivered'&&parcelKey(p)==='COMPLETED'||key==='returned'&&isReturn(p)||key==='review'&&parcelKey(p)==='COMPLETION_REVIEW'
const laneCounts=computed(()=>Object.fromEntries(workflowLanes.map(tab=>[tab.value,rows.value.filter(p=>laneMatches(p,tab.value)).length])))
const stateOptions=computed(()=>Object.entries(carrierStatusLabels).filter(([key])=>lane.value==='all'&&key!=='LOCKED'||lane.value==='requested'&&key==='REQUESTED'||lane.value==='accepted'&&acceptedStates.includes(key)||lane.value==='delivered'&&key==='COMPLETED'||lane.value==='review'&&key==='COMPLETION_REVIEW'||lane.value==='returned'&&(key.includes('BACKWARD')||key==='TRANSIT_TO_ORIGIN_BRANCH'||key==='RETURN_COMPLETED')))
function selectLane(value:string){lane.value=value;parcelState.value='all';page.value=1}
function stateTone(p:Parcel){return isReturn(p)?'return':parcelKey(p)==='COMPLETED'?'success':parcelKey(p)==='COMPLETION_REVIEW'?'pending':p.itemStatus==='REQUESTED'||p.itemStatus==='LOCKED'?'pending':acceptedStates.includes(p.itemStatus)?'transit':'neutral'}
function carrierBillLink(p:Parcel){return p.trackingId&&/^\d{8,30}$/.test(p.trackingId)?'https://app.anousith.express/landing/search_tracking/bill_share?tacking_number='+encodeURIComponent(p.trackingId):''}
function receiptDate(p:Parcel){if(!p.originReceiveDate)return '';const date=new Date(p.originReceiveDate);return Number.isFinite(date.getTime())?date.toLocaleString('en-GB',{timeZone:'Asia/Vientiane',dateStyle:'medium',timeStyle:'short'}):''}

const missing=computed(()=>rows.value.filter(p=>!p.linkedOrderId).length)
const billSources=[
 {value:'all',label:{lo:'ທຸກແຫຼ່ງທີ່ມາ',th:'ทุกแหล่งที่มา',en:'All bill sources'}},
 {value:'packdee_booked',label:{lo:'ສ້າງບິນຈາກ Packdee',th:'สร้างบิลจาก Packdee',en:'Booked in Packdee'}},
 {value:'carrier_unlinked',label:{lo:'ບິນຂົນສົ່ງຍັງບໍ່ເຊື່ອມ',th:'บิลขนส่งยังไม่เชื่อม',en:'Unlinked carrier bill'}},
 {value:'carrier_imported',label:{lo:'ນຳເຂົ້າເປັນ Order',th:'นำเข้าเป็นออเดอร์',en:'Imported as order'}},
 {value:'linked_unknown',label:{lo:'ເຊື່ອມແລ້ວ · ບໍ່ຮູ້ແຫຼ່ງສ້າງ',th:'เชื่อมแล้ว · ไม่ทราบแหล่งสร้าง',en:'Linked · booking source unverified'}},
] as const
const billSource=(p:Parcel)=>p.billSource|| (p.linkedOrderId?'linked_unknown':'carrier_unlinked')
const sourceLabel=(p:Parcel)=>l(billSources.find(s=>s.value===billSource(p))?.label||billSources[4]!.label)
const bookedCount=computed(()=>rows.value.filter(p=>billSource(p)==='packdee_booked').length)

const phone=(s:string)=>s.replace(/[^0-9]/g,'').replace(/^(00856|856)/,'').replace(/^0?(20|30)(?=\d{7,8}$)/,'')
const filtered=computed(()=>rows.value.filter(p=>{
 if(!laneMatches(p,lane.value)||parcelState.value!=='all'&&parcelKey(p)!==parcelState.value)return false
 if(billType.value==='cod'&&String(p.isCod)!=='1')return false
 if(scope.value!=='all'&&billSource(p)!==scope.value)return false
 const q=search.value.trim().toLowerCase()
 return !q||[p.trackingId,p._id,p.itemName,p.receiverName,p.receiverPhone].some(x=>String(x||'').toLowerCase().includes(q))||(/^\+?[\d\s()-]+$/.test(q)&&phone(p.receiverPhone||'').includes(phone(q)))
}))
const visible=computed(()=>filtered.value.slice((page.value-1)*pageSize.value,page.value*pageSize.value))
const labelSelection=ref<string[]>([])
const labelError=ref(''),labelLoading=ref(false)
let labelRevision=0
function canPrintParcel(p:Parcel){
 return eligibleCarrierLabel(p)
}
const printableParcels=computed(()=>visible.value.filter(canPrintParcel))
const selectedParcels=computed(()=>printableParcels.value.filter(p=>labelSelection.value.includes(p.trackingId)))
function selectParcelLabels(){labelSelection.value=printableParcels.value.slice(0,100).map(p=>p.trackingId)}
async function printParcels(parcels:Parcel[]){
 const workspace=activeAccount.value?.id
 if(!workspace||labelLoading.value||!parcels.length||parcels.some(p=>!canPrintParcel(p)))return
 const key=++labelRevision
 labelError.value='';labelLoading.value=true
 let local:Order[]=[]
 if(parcels.some(p=>p.linkedOrderId)){
  try{const result=await $fetch<ItemsResponse<Order>>('/api/proxy/api/v1/orders',{headers:{'X-Packdee-Workspace':workspace},retry:0});local=(result.items||[]).filter(o=>o.accountId===workspace)}catch{}
 }
 if(key!==labelRevision||workspace!==activeAccount.value?.id)return
 labelLoading.value=false
 const labels:ParcelLabel[]=parcels.map(p=>({code:p.trackingId,codeKind:'carrier',carrier:'Anousith Express',recipient:p.receiverName,phone:p.receiverPhone,destination:p.destBranchId?.branch_name||'',sender:activeAccount.value?.name||'',origin:p.originBranchId?.branch_name||'',contents:p.itemName,packingItems:carrierLabelPackingItems(p,local),cod:cod(p),serviceFee:p.packagePrice==null?undefined:money(p.packagePrice),reference:p.linkedOrderNumber}))
 try{if(openParcelLabels(labels))return}catch{}
 labelError.value=l({lo:'ເປີດໜ້າພິມບໍ່ໄດ້. ກວດຂໍ້ມູນແລ້ວລອງໃໝ່.',th:'เปิดหน้าพิมพ์ไม่ได้ ตรวจข้อมูลแล้วลองใหม่',en:'Unable to open print preview. Check data and retry.'})
}
watch([from,through,()=>activeAccount.value?.id,search,scope,billType,parcelState,lane,page,rows],()=>{labelRevision++;labelLoading.value=false;labelSelection.value=[];labelError.value='';closeParcelLabels()})
onBeforeUnmount(()=>{labelRevision++;closeParcelLabels()})
const valid=computed(()=>!!from.value&&!!through.value&&through.value<=today&&Date.parse(through.value)>=Date.parse(from.value)&&(Date.parse(through.value)-Date.parse(from.value))/86400000<=30)
const money=(value:number|null|undefined,cur='LAK')=>value==null?'—':Number(value).toLocaleString('en-US')+' '+cur
function cod(p:Parcel){
 if(p.requestedOnly||p.statusOnly)return '—'
 if(String(p.isCod)==='0')return l({lo:'ບໍ່ເກັບ COD',th:'ไม่เก็บ COD',en:'Non-COD'})
 if(String(p.isCod)!=='1')return '—'
 return [p.itemValueKIP==null?null:money(p.itemValueKIP),p.itemValueTHB?money(p.itemValueTHB,'THB'):null,p.itemValueUSD?money(p.itemValueUSD,'USD'):null].filter(Boolean).join(' · ')||'—'
}
async function load(refresh=false){
 const workspace=activeAccount.value?.id
 if(!workspace||!valid.value||busy.value)return
 const token=++revision
 problem.value='';busy.value=true
 try{
  const result=await $fetch<Inbox>('/api/anousith/inbox',{query:{from:from.value,through:through.value,refresh:refresh?'1':'0'},headers:{'X-Packdee-Workspace':workspace},retry:0})
  if(token===revision&&workspace===activeAccount.value?.id)inbox.value=result
 }catch(error){if(token===revision){const detail=describeAnousithError(error);problem.value=l(detail.text)+" ("+detail.diagnostic+")"}}
 finally{if(token===revision)busy.value=false}
}
watch([from,through,()=>activeAccount.value?.id],()=>{revision++;inbox.value=undefined;busy.value=false;problem.value='';page.value=1;search.value='';if(valid.value)void load()})
watch([search,scope,billType,parcelState,lane,pageSize],()=>{page.value=1})

const tr = (lo: string, th: string, en: string) => l({ lo, th, en })
type DraftLine = { id: string; productId: string; variant: string; quantity: number | string; unitPrice: number | string }
const newLine = (): DraftLine => ({ id: crypto.randomUUID(), productId: '', variant: '', quantity: 1, unitPrice: '' })
const adopting = shallowRef<Parcel>()
const catalog = shallowRef<Product[]>([])
const warehouses = shallowRef<Warehouse[]>([])
const adoptLines = ref<DraftLine[]>([])
const adoptDate = ref('')
const adoptWarehouse = ref('')
const adoptMode = ref<ExternalOrderStockMode | ''>('')
const shipFee = ref<number | string>(0)
const discount = ref<number | string>(0)
const adoptConfirmed = ref(false)
const adoptBusy = ref(false)
const adoptLoading = ref(false)
const adoptProblem = ref('')
const adopted = shallowRef<Order>()
const pendingAdoption=shallowRef<PendingCarrierAdoption|null>(null)
const recoveryReady=ref(false), recoveryError=ref(''), recoveryBusy=ref(false)
function adoptIdentity(){return {workspace:activeAccount.value?.id||'',actor:String(user.value?.id||'')}}
function restoreAdoption(){
 recoveryReady.value=false;pendingAdoption.value=null;recoveryError.value='';recoveryBusy.value=false
 if(!import.meta.client)return
 const {workspace,actor}=adoptIdentity();if(!workspace||!actor)return
 try{
  pendingAdoption.value=restoreCarrierAdoption(localStorage.getItem(carrierAdoptionKey(workspace,actor)),workspace,actor)
  recoveryReady.value=true
 }catch{recoveryError.value=tr('ອ່ານ Order ທີ່ຄ້າງບໍ່ໄດ້. ກວດກາບິນເດີມກ່ອນ.', 'อ่านออเดอร์ค้างไม่ได้ ตรวจบิลเดิมก่อน', 'Pending adoption unavailable. Check the existing bill before recording again.')}
}
function clearAdoption(workspace:string,actor:string){
 try{localStorage.removeItem(carrierAdoptionKey(workspace,actor));pendingAdoption.value=null}
 catch{recoveryError.value=tr('ບັນທຶກແລ້ວ ແຕ່ລຶບສະຖານະຄ້າງບໍ່ໄດ້. ກວດ Order ເດີມ.', 'บันทึกแล้ว แต่ล้างสถานะค้างไม่ได้ ตรวจออเดอร์เดิม', 'Order saved but pending state could not be cleared. Verify the original order.')}
}
function showAdoptionResult(order:Order,tracking:string){
 adopted.value=order
 if(inbox.value)inbox.value={...inbox.value,rows:rows.value.map(row=>row.trackingId===tracking?{...row,linkedOrderId:order.id,linkedOrderNumber:order.orderNumber,billSource:'carrier_imported'}:row)}
 closeAdopt()
}
async function retryAdoption(){
 const {workspace,actor}=adoptIdentity(),pending=pendingAdoption.value
 if(!pending||recoveryBusy.value||pending.workspace!==workspace||pending.actor!==actor||!recoveryReady.value)return
 recoveryBusy.value=true;recoveryError.value=''
 try{
  const order=await $fetch<Order>('/api/proxy/api/v1/anousith/adopt',{method:'POST',headers:{'X-Packdee-Workspace':workspace},body:pending.payload,retry:0})
  if(adoptIdentity().workspace!==workspace||adoptIdentity().actor!==actor)return
  showAdoptionResult(order,pending.payload.tracking)
  clearAdoption(workspace,actor)
 }catch{if(adoptIdentity().workspace===workspace&&adoptIdentity().actor===actor)recoveryError.value=tr('ຍັງບໍ່ຢືນຢັນ Order ເດີມ. ກວດກາບິນ ແລະເຊື່ອມບັນຊີກ່ອນ.', 'ยังไม่ยืนยันออเดอร์เดิม ตรวจบิลและการเชื่อมบัญชี', 'Original order remains unconfirmed. Check the bill and connection.')}
 finally{if(adoptIdentity().workspace===workspace&&adoptIdentity().actor===actor)recoveryBusy.value=false}
}
let adoptRequest = ''
let adoptionVersion = 0

function canAdopt(parcel: Parcel) {
 return recoveryReady.value&&!pendingAdoption.value&&!inbox.value?.partial && can('orders:create') && !parcel.requestedOnly && !parcel.statusOnly && !parcel.invalidMonetaryFields && !parcel.linkedOrderId && !isReturn(parcel) && parcelKey(parcel)!=='COMPLETION_REVIEW'
  && ['REQUESTED', 'LOCKED', 'ORIGIN_BRANCH_RECEIVED_FORWARD', 'TRANSIT_TO_DEST_BRANCH', 'DEST_BRANCH_RECEIVED_FORWARD', 'COMPLETED'].includes(parcel.itemStatus)
  && String(parcel.isCod) === '1' && Number.isSafeInteger(parcel.itemValueKIP) && Number(parcel.itemValueKIP) > 0
  && !parcel.itemValueTHB && !parcel.itemValueUSD && !!parcel.receiverName?.trim() && !!phone(parcel.receiverPhone || '')
}
function closeAdopt() {
 adoptionVersion++
 adopting.value = undefined
 adoptBusy.value = false
 adoptLoading.value = false
 catalog.value = []
 warehouses.value = []
 adoptLines.value = []
 adoptProblem.value = ''
 adoptConfirmed.value = false
}
async function openAdopt(parcel: Parcel) {
 const workspace = activeAccount.value?.id
 if (!workspace || !canAdopt(parcel) || adoptBusy.value || linkBusy.value) return
 closeAdopt()
 linking.value = undefined
 adopted.value = undefined
 const version = adoptionVersion
 adopting.value = parcel
 adoptRequest = crypto.randomUUID()
 adoptLines.value = [newLine()]
 adoptDate.value = ''
 adoptWarehouse.value = ''
 adoptMode.value = ''
 shipFee.value = 0
 discount.value = 0
 adoptLoading.value = true
 try {
  const options = { headers: { 'X-Packdee-Workspace': workspace }, retry: 0 }
  const [products, locations] = await Promise.all([
   $fetch<ItemsResponse<Product>>('/api/proxy/api/v1/products', options),
   $fetch<ItemsResponse<Warehouse>>('/api/proxy/api/v1/warehouses', options),
  ])
  if (version !== adoptionVersion || workspace !== activeAccount.value?.id) return
  catalog.value = (products.items || []).filter(product => product.status === 'active' && (!product.currency || product.currency === 'LAK'))
  warehouses.value = (locations.items || []).filter(warehouse => warehouse.isActive)
 } catch {
  if (version === adoptionVersion) adoptProblem.value = tr('ໂຫຼດສິນຄ້າ ຫຼື ສາງບໍ່ສຳເລັດ', 'โหลดสินค้าหรือคลังไม่สำเร็จ', 'Could not load products or warehouses.')
 } finally {
  if (version === adoptionVersion) adoptLoading.value = false
 }
}
function skuChoices(product: Product) {
 try {
  const variants: ProductVariant[] = JSON.parse(product.variants || '[]')
  if (!Array.isArray(variants)) return []
  if (variants.length) return variants.filter(row => Number(row.price ?? product.salePrice) > 0).map(row => ({
   color: row.color === '-' ? '' : row.color,
   size: row.size === '-' ? '' : row.size,
   sku: row.sku,
  }))
 } catch { return [] }
 if (!(Number(product.salePrice) > 0)) return []
 const colors = (product.colors || '').split(',').map(value => value.trim())
 const sizes = (product.sizes || '').split(',').map(value => value.trim())
 return colors.flatMap(color => sizes.map(size => ({ color, size, sku: undefined })))
}
const skus = computed(() => new Map(catalog.value.map(product => [product.id, skuChoices(product)])))
function selectProduct(line: DraftLine) {
 const options = skus.value.get(line.productId) || []
 line.variant = options.length === 1 ? '0' : ''
 line.unitPrice = ''
}
const whole = (value: number | string, min: number, max = Number.MAX_SAFE_INTEGER) =>
 value !== '' && Number.isSafeInteger(Number(value)) && Number(value) >= min && Number(value) <= max
const subtotal = computed(() => adoptLines.value.reduce((total, line) => total + Number(line.quantity) * Number(line.unitPrice), 0))
const adoptTotal = computed(() => subtotal.value + Number(shipFee.value) - Number(discount.value))
const adoptItems = computed(() => adoptLines.value.flatMap(line => {
 const sku = line.variant === '' ? undefined : skus.value.get(line.productId)?.[Number(line.variant)]
 if (!sku || !whole(line.quantity, 1, 1000000) || !whole(line.unitPrice, 1, 1e11)) return []
 return [{ productId: line.productId, color: sku.color, size: sku.size, quantity: Number(line.quantity), unitPrice: Number(line.unitPrice) }]
}))
const adoptReady = computed(() => !!adopting.value && canAdopt(adopting.value)
 && !!adoptDate.value && adoptDate.value <= today && !!adoptMode.value
 && warehouses.value.some(warehouse => warehouse.id === adoptWarehouse.value)
 && adoptLines.value.length > 0 && adoptLines.value.length <= 30 && adoptItems.value.length === adoptLines.value.length
 && whole(shipFee.value, 0) && whole(discount.value, 0) && Number.isSafeInteger(subtotal.value + Number(shipFee.value))
 && adoptTotal.value === adopting.value.itemValueKIP)
watch([adoptDate, adoptWarehouse, adoptMode, shipFee, discount, adoptLines], () => { adoptConfirmed.value = false }, { deep: true })
watch(() => [activeAccount.value?.id,user.value?.id], () => { closeAdopt(); adopted.value = undefined;restoreAdoption() })
async function saveAdopt() {
 const {workspace,actor}=adoptIdentity()
 const parcel = adopting.value
 if (!workspace || !actor || !parcel || !adoptReady.value || !adoptMode.value || !adoptConfirmed.value || adoptBusy.value) return
 const version = adoptionVersion
 const body: ExternalOrderAdoption = {
  requestKey: adoptRequest, tracking: parcel.trackingId, warehouseId: adoptWarehouse.value, saleDate: adoptDate.value,
  stockMode: adoptMode.value, shippingFee: Number(shipFee.value), discount: Number(discount.value), confirmed: true,
  items: adoptItems.value,
 }
 const pending={workspace,actor,payload:body}
 try{localStorage.setItem(carrierAdoptionKey(workspace,actor),JSON.stringify(pending));pendingAdoption.value=pending}
 catch{adoptProblem.value=tr('ບັນທຶກຄຳຂໍບໍ່ໄດ້; ຍັງບໍ່ໄດ້ສົ່ງ.', 'บันทึกคำขอไม่ได้ ยังไม่ได้ส่ง', 'Could not save the pending request. Nothing was sent.');return}
 adoptBusy.value = true
 adoptProblem.value = ''
 try {
  const order = await $fetch<Order>('/api/proxy/api/v1/anousith/adopt', {
   method: 'POST', headers: { 'X-Packdee-Workspace': workspace }, body, retry: 0,
  })
  if (version !== adoptionVersion || workspace !== activeAccount.value?.id||adoptIdentity().actor!==actor) return
  showAdoptionResult(order,parcel.trackingId)
  clearAdoption(workspace,actor)
 } catch(error:any) {
  if (version === adoptionVersion&&adoptIdentity().actor===actor&&adoptIdentity().workspace===workspace){
   const status=Number(error?.statusCode||error?.response?.status||0),code=checkoutErrorCode(error)
   if(freshAdoptionRejected(status,code,false)){
    clearAdoption(workspace,actor)
    adoptProblem.value=tr('ບັນທຶກບໍ່ສຳເລັດ. ກວດຍອດ COD ແລະສະຕັອກ.', 'บันทึกไม่สำเร็จ ตรวจ COD และสต็อก', 'Check COD and stock before saving.')
   }else{
    closeAdopt()
    recoveryError.value=tr('ຍັງບໍ່ຢືນຢັນຜົນ. ກວດຄຳຂໍເດີມກ່ອນສ້າງໃໝ່.', 'ยังไม่ยืนยันผล ตรวจคำขอเดิมก่อนสร้างใหม่', 'Outcome not confirmed. Recover the original request before creating another.')
   }
  }
 } finally {
  if (version === adoptionVersion) adoptBusy.value = false
 }
}

onMounted(()=>{restoreAdoption();void load()})
</script>
<template>
 <section class="carrier-inbox">
  <div v-if="pendingAdoption||recoveryError" class="sheet" role="status">
   <strong>{{tr('ກວດ Order ຈາກບິນຂົນສົ່ງທີ່ຄ້າງ','ตรวจออเดอร์จากบิลขนส่งที่ค้าง','Recover pending carrier order')}}</strong>
   <p v-if="pendingAdoption" class="muted">{{pendingAdoption.payload.tracking}} · {{tr('ປະຫວັດນອກ Packdee ເບິ່ງເທົ່ານັ້ນ. ກວດ Order ເດີມຖ້າເຄີຍສ້າງໄວ້.','ประวัติภายนอกดูได้เท่านั้น ตรวจออเดอร์เดิมหากเคยสร้างไว้','External history is read-only. Review any previously created order.')}}</p>
   <p v-if="recoveryError" role="alert">{{recoveryError}}</p>
   <NuxtLink v-if="pendingAdoption" to="/orders">{{tr('ເບິ່ງ Order ເດີມ','ดูออเดอร์เดิม','Review existing orders')}}</NuxtLink>
  </div>
  <AppPageHeader :title="l({lo:'ບິນຂົນສົ່ງ',th:'บิลขนส่ง',en:'Carrier bills'})">
   <AppBackButton/>
  </AppPageHeader>
  <div class="sheet carrier-tools">
   <nav class="provider-nav" :aria-label="l({lo:'ຂົນສົ່ງ',th:'ขนส่ง',en:'Shipping providers'})">
    <span class="provider-active"><v-icon icon="mdi-truck-outline" size="18"/>Anousith · Sync</span>
    <NuxtLink :to="{path:'/orders',query:{carrier:'manual'}}"><v-icon icon="mdi-truck-delivery-outline" size="18"/>{{l({lo:'ຂົນສົ່ງອື່ນ (Manual)',th:'ขนส่งอื่น (Manual)',en:'Other carriers (manual)'})}}</NuxtLink>
    <NuxtLink :to="{path:'/orders',query:{carrier:'Store Pickup'}}"><v-icon icon="mdi-store-outline" size="18"/>{{l({lo:'ຮັບເອງ',th:'รับเอง',en:'Store pickup'})}}</NuxtLink>
   </nav>
   <header class="intro">
    <h2>Anousith Express</h2>
    <NuxtLink class="history-link" to="/orders/carrier-history">{{l({lo:'ປະຫວັດບິນທັງໝົດ',th:'ประวัติบิลทั้งหมด',en:'All bill history'})}}</NuxtLink>
    <v-btn color="primary" prepend-icon="mdi-sync" :loading="busy" :disabled="!valid||busy" @click="load(true)">Sync</v-btn>
   </header>
   <details class="carrier-period"><summary><v-icon icon="mdi-calendar-range" size="18"/> {{from}} – {{through}} <v-icon icon="mdi-chevron-down" size="18"/></summary><div class="range">
    <label>{{l({lo:'ຈາກວັນທີ',th:'จากวันที่',en:'From'})}}<input v-model="from" type="date" :max="today"></label>
    <label>{{l({lo:'ເຖິງວັນທີ',th:'ถึงวันที่',en:'Through'})}}<input v-model="through" type="date" :max="today"></label>
   </div></details>
   <p v-if="!valid" role="alert">{{l({lo:'ເລືອກຊ່ວງວັນທີບໍ່ເກີນ 31 ມື້.',th:'เลือกช่วงวันที่ไม่เกิน 31 วัน',en:'Select up to 31 days.'})}}</p>
   <p v-if="inbox?.partial" role="alert" class="muted">{{l({lo:"ດຶງໄດ້ພຽງບາງສ່ວນ. ບໍ່ນັບເປັນບິນທັງໝົດ; ຂໍ້ມູນຊຸດເກົ່າຍັງຮັກສາໄວ້.",th:"ซิงค์ได้บางส่วน ไม่ใช่ข้อมูลบิลทั้งหมด ข้อมูลชุดเดิมยังคงอยู่",en:"Partial carrier results only. The last complete snapshot is preserved."})}} ({{inbox.warningCode}})</p>
   <p v-if="inbox?.fetchedAt" class="muted">{{l({lo:'Sync ຫຼ້າສຸດ',th:'ซิงค์ล่าสุด',en:'Last synced'})}}: {{formatBusinessDateTime(inbox.fetchedAt)}}</p>
   <details class="carrier-summary"><summary>{{l({lo:'ສະຫຼຸບບິນ',th:'สรุปบิล',en:'Bill summary'})}} · {{rows.length}} </summary>
   <div v-if="inbox?.fetchedAt" class="counts">
    <div><span>{{inbox?.partial?l({lo:'ບິນທີ່ດຶງໄດ້',th:'บิลที่ดึงได้',en:'Retrieved bills'}):l({lo:'ບິນທັງໝົດ',th:'บิลทั้งหมด',en:'All bills'})}}</span><strong>{{rows.length}}</strong></div>
    <div><span>{{l({lo:'ຍັງບໍ່ເຊື່ອມ Order',th:'ยังไม่เชื่อมออเดอร์',en:'Unlinked'})}}</span><strong>{{missing}}</strong></div>
    <div><span>{{l({lo:'ສ້າງຈາກ Packdee',th:'สร้างจาก Packdee',en:'Packdee booked'})}}</span><strong>{{bookedCount}}</strong></div>
   </div>
   <p class="muted">{{l({lo:'ບິນຂົນສົ່ງບໍ່ແມ່ນລາຍຮັບ. ສະຫຼຸບ COD ບໍ່ແມ່ນການໂອນເງິນ. ບິນນອກ Packdee ເບິ່ງປະຫວັດເທົ່ານັ້ນ; ບໍ່ສ້າງ Order, ບໍ່ຕັດ Stock, ບໍ່ນັບລາຍຮັບ.',th:'บิลขนส่งไม่ใช่รายได้ สรุป COD ไม่ใช่การโอนเงิน บิลนอก Packdee ดูประวัติเท่านั้น ไม่สร้างออเดอร์ ไม่ตัดสต็อก และไม่นับรายรับ',en:'A carrier bill is not revenue. COD summary is not a transfer. External bills are view-only: no order, stock, or revenue changes.'})}}</p>
   </details>
  </div>
  <div v-if="problem" class="sheet" role="alert">{{problem}} <NuxtLink to="/settings/shipping">{{l({lo:'ຕັ້ງຄ່າຂົນສົ່ງ',th:'ตั้งค่าขนส่ง',en:'Shipping settings'})}}</NuxtLink></div>
  <p v-if="adopted" class="sheet" role="status">
   {{tr('ບັນທຶກອໍເດີແລ້ວ', 'บันทึกออเดอร์แล้ว', 'Order recorded')}}
   <NuxtLink :to="{ path: '/orders', query: { order: adopted.id } }">{{adopted.orderNumber}}</NuxtLink>
  </p>
  <AppEditorDialog :model-value="!!adopting" :persistent="adoptBusy" max-width="640"
   @update:model-value="open => { if (!open && !adoptBusy) closeAdopt() }">
   <v-card v-if="adopting">
    <v-card-title>{{tr('ບັນທຶກບິນເປັນອໍເດີ', 'บันทึกบิลเป็นออเดอร์', 'Record bill as order')}}</v-card-title>
    <v-card-text>
     <p class="muted">{{adopting.trackingId}} · COD {{cod(adopting)}}</p>
     <v-progress-linear v-if="adoptLoading" indeterminate color="primary"/>
     <p v-if="adoptProblem" role="alert" class="adopt-error">{{adoptProblem}}</p>
     <p v-if="!adoptLoading && !adoptProblem && (!catalog.length || !warehouses.length)" class="muted">
      {{tr('ຕ້ອງມີສິນຄ້າ LAK ແລະສາງທີ່ເປີດໃຊ້ງານ', 'ต้องมีสินค้า LAK และคลังที่เปิดใช้งาน', 'An active LAK product and warehouse are required.')}}
     </p>
     <fieldset v-if="!adoptLoading && catalog.length && warehouses.length" class="adopt-fields" :disabled="adoptBusy">
      <div class="adopt-grid">
       <label>{{tr('ວັນທີຂາຍຈິງ', 'วันที่ขายจริง', 'Actual sale date')}}
        <input v-model="adoptDate" type="date" :max="today">
       </label>
       <label>{{tr('ສາງ', 'คลัง', 'Warehouse')}}
        <select v-model="adoptWarehouse">
         <option value="" disabled>—</option>
         <option v-for="warehouse in warehouses" :key="warehouse.id" :value="warehouse.id">{{warehouse.name}}</option>
        </select>
       </label>
      </div>
      <div v-for="(line, index) in adoptLines" :key="line.id" class="adopt-line">
       <div class="adopt-line-head">
        <strong>{{tr('ສິນຄ້າ', 'สินค้า', 'Item')}} {{index + 1}}</strong>
        <v-btn type="button" variant="text" icon="mdi-close" :disabled="adoptLines.length === 1 || adoptBusy"
         :aria-label="tr('ລຶບລາຍການ', 'ลบรายการ', 'Remove item')" @click="adoptLines.splice(index, 1)"/>
       </div>
       <div class="adopt-grid">
        <label>{{tr('ສິນຄ້າ', 'สินค้า', 'Product')}}
         <select v-model="line.productId" @change="selectProduct(line)">
          <option value="" disabled>—</option>
          <option v-for="product in catalog" :key="product.id" :value="product.id">{{product.name}}{{product.code ? ' · ' + product.code : ''}}</option>
         </select>
        </label>
        <label>SKU
         <select v-model="line.variant" :disabled="!line.productId">
          <option value="" disabled>—</option>
          <option v-for="(sku, skuIndex) in skus.get(line.productId)" :key="skuIndex" :value="String(skuIndex)">
           {{[sku.sku, sku.color, sku.size].filter(Boolean).join(' · ') || tr('ສິນຄ້າຫຼັກ', 'สินค้าหลัก', 'Base product')}}
          </option>
         </select>
        </label>
        <label>{{tr('ຈຳນວນ', 'จำนวน', 'Quantity')}}<NumericInput v-model.number="line.quantity"  min="1" max="1000000" step="1"/></label>
        <label>{{tr('ລາຄາຂາຍຈິງ / ໜ່ວຍ', 'ราคาขายจริง / หน่วย', 'Actual unit price')}} · LAK<NumericInput v-model.number="line.unitPrice"  min="1" step="1"/></label>
       </div>
      </div>
      <v-btn type="button" variant="text" prepend-icon="mdi-plus" :disabled="adoptLines.length >= 30 || adoptBusy" @click="adoptLines.push(newLine())">
       {{tr('ເພີ່ມສິນຄ້າ', 'เพิ่มสินค้า', 'Add item')}}
      </v-btn>
      <div class="adopt-grid">
       <label>{{tr('ຄ່າສົ່ງທີ່ເກັບຈາກລູກຄ້າ', 'ค่าส่งที่เก็บจากลูกค้า', 'Shipping charged to customer')}} · LAK<NumericInput v-model.number="shipFee"  min="0" step="1"/></label>
       <label>{{tr('ສ່ວນຫຼຸດ', 'ส่วนลด', 'Discount')}} · LAK<NumericInput v-model.number="discount"  min="0" step="1"/></label>
      </div>
      <label>{{tr('ການຈັດການສະຕັອກ', 'การจัดการสต็อก', 'Stock handling')}}
       <select v-model="adoptMode">
        <option value="" disabled>—</option>
        <option value="deduct_now">{{tr('ຕັດສະຕັອກຈາກສາງຕອນນີ້', 'ตัดสต็อกจากคลังตอนนี้', 'Deduct stock now')}}</option>
        <option value="already_accounted">{{tr('ໄດ້ຕັດສະຕັອກໄປແລ້ວ', 'ตัดสต็อกไปแล้ว', 'Stock already accounted for')}}</option>
       </select>
      </label>
      <p class="adopt-total">
       <strong>{{tr('ຍອດອໍເດີ', 'ยอดออเดอร์', 'Order total')}} {{money(adoptTotal)}}</strong>
       <span>{{adoptTotal === adopting.itemValueKIP
        ? tr('ກົງກັບຍອດ COD', 'ตรงกับยอด COD', 'Matches COD')
        : tr('ຍອດຕ້ອງກົງກັບ COD', 'ยอดต้องตรงกับ COD', 'Total must match COD')}}</span>
      </p>
      <label class="confirm-link">
       <input v-model="adoptConfirmed" type="checkbox" :disabled="!adoptReady">
       {{tr('ຂ້ອຍກວດການຂາຍ ແລະວິທີຈັດການສະຕັອກແລ້ວ', 'ตรวจสอบการขายและวิธีจัดการสต็อกแล้ว', 'I verified the sale and stock handling.')}}
      </label>
     </fieldset>
    </v-card-text>
    <v-card-actions>
     <v-btn variant="text" :disabled="adoptBusy" @click="closeAdopt">{{tr('ຍົກເລີກ', 'ยกเลิก', 'Cancel')}}</v-btn>
     <v-btn color="primary" variant="flat" :disabled="!adoptReady || !adoptConfirmed" :loading="adoptBusy" @click="saveAdopt">
      {{tr('ບັນທຶກອໍເດີ', 'บันทึกออเดอร์', 'Record order')}}
     </v-btn>
    </v-card-actions>
   </v-card>
  </AppEditorDialog>
  <div v-if="linking" class="sheet">
    <h2>{{l({lo:'ເຊື່ອມບິນກັບ Order ທີ່ມີຢູ່',th:'เชื่อมบิลกับออเดอร์เดิม',en:'Link bill to existing order'})}} · {{linking.trackingId}}</h2>
    <p class="muted">{{l({lo:'ບໍ່ສ້າງບິນຂົນສົ່ງໃໝ່ ແລະບໍ່ຕັດ Stock ຊ້ຳ.',th:'ไม่สร้างบิลขนส่งใหม่และไม่ตัดสต็อกซ้ำ',en:'No new shipment or duplicate stock deduction.'})}}</p>
    <label>Order<select v-model="linkOrder"><option value="">—</option><option v-for="o in choices" :key="o.id" :value="o.id">{{o.orderNumber}} · {{o.customerName}} · {{o.codAmount||o.totalAmount}} {{o.currency}}</option></select></label>
    <label class="confirm-link"><input v-model="linkConfirm" type="checkbox">{{l({lo:'ກວດແລ້ວວ່າເປັນການຂາຍດຽວກັນ.',th:'ตรวจแล้วว่าเป็นการขายเดียวกัน',en:'I verified that this is the same sale.'})}}</label>
    <p v-if="linkError" role="alert">{{linkError}}</p>
    <v-btn color="primary" :disabled="!linkOrder||!linkConfirm||linkBusy" :loading="linkBusy" @click="saveLink">{{l({lo:'ເຊື່ອມ Order',th:'เชื่อมออเดอร์',en:'Link order'})}}</v-btn><v-btn variant="text" :disabled="linkBusy" @click="linking=undefined">{{l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'})}}</v-btn>
   </div>
  <div v-if="inbox?.fetchedAt" class="sheet bill-list">
   <nav class="bill-lanes" :aria-label="l({lo:'ຂັ້ນຕອນພັດສະດຸ',th:'ขั้นตอนพัสดุ',en:'Parcel workflow'})">
    <button v-for="tab in workflowLanes" :key="tab.value" type="button" :aria-pressed="lane===tab.value" @click="selectLane(tab.value)"><span>{{l(tab.label)}}</span><strong>{{busy||inbox?.partial?'—':laneCounts[tab.value]??0}}</strong></button>
   </nav>
   <div class="carrier-search"><label>{{l({lo:'ຄົ້ນຫາ Tracking / ເບີໂທ',th:'ค้นหา Tracking / เบอร์โทร',en:'Search tracking / phone'})}}<input v-model="search" type="search" autocomplete="off"></label></div>
   <details class="carrier-advanced"><summary><v-icon icon="mdi-filter-variant" size="18"/> {{l({lo:'ຕົວກອງເພີ່ມ',th:'ตัวกรองเพิ่ม',en:'More filters'})}}</summary>
   <div class="filters">
    <label>{{l({lo:'ບິນຝາກ / COD',th:'บิลฝาก / COD',en:'Parcel / COD'})}}<select v-model="billType"><option value="all">{{l({lo:'ບິນຝາກພັດສະດຸ',th:'บิลฝากพัสดุ',en:'All parcel bills'})}}</option><option value="cod">{{l({lo:'ບິນມີ COD',th:'บิลมี COD',en:'COD bills'})}}</option></select></label>
    <label>{{l({lo:'ສະຖານະຂົນສົ່ງ',th:'สถานะขนส่ง',en:'Carrier status'})}}<select v-model="parcelState"><option value="all">{{l({lo:'ທັງໝົດ',th:'ทั้งหมด',en:'All'})}}</option><option v-for="[key,label] in stateOptions" :key="key" :value="key">{{l(label)}}</option></select></label>
    <label>{{l({lo:'ທີ່ມາບິນ',th:'ที่มาบิล',en:'Bill source'})}}<select v-model="scope"><option v-for="source in billSources" :key="source.value" :value="source.value">{{l(source.label)}}</option></select></label>
   </div>
   </details>
   <p class="muted">{{filtered.length?((page-1)*pageSize+1):0}}–{{Math.min(page*pageSize,filtered.length)}} / {{filtered.length}} {{l({lo:'ລາຍການ',th:'รายการ',en:'results'})}}</p>
   <div v-if="printableParcels.length" class="bill-actions" style="margin:8px 0">
    <v-btn variant="text" size="small" @click="selectParcelLabels">{{l({lo:'ເລືອກບິນໃນໜ້ານີ້',th:'เลือกบิลในหน้านี้',en:'Select this page'})}}</v-btn>
    <v-btn v-if="labelSelection.length" variant="text" size="small" @click="labelSelection=[]">{{l({lo:'ລ້າງ',th:'ล้าง',en:'Clear'})}}</v-btn>
    <v-btn color="primary" size="small" prepend-icon="mdi-printer" :disabled="!selectedParcels.length||labelLoading||busy" :loading="labelLoading" @click="printParcels(selectedParcels)">{{l({lo:'ພິມສະຕິກເກີ',th:'พิมพ์สติกเกอร์',en:'Print labels'})}} ({{selectedParcels.length}})</v-btn>
   </div>
   <p v-if="labelError" role="alert">{{labelError}}</p>
   <article v-for="parcel in visible" :key="parcel._id||parcel.trackingId" class="bill">
    <header class="bill-head">
     <div class="bill-identity"><v-icon icon="mdi-package-variant-closed" size="24" class="parcel-icon"/><div class="bill-title"><strong>{{parcel.requestedOnly?l({lo:'ບິນລໍຖ້າສາຂາຮັບ',th:'บิลรอสาขารับ',en:'Awaiting branch acceptance'}):parcel.statusOnly?l({lo:'ສະເພາະສະຖານະຂົນສົ່ງ',th:'เฉพาะสถานะขนส่ง',en:'Carrier status only'}):parcel.itemName||'—'}}</strong><small>Tracking: {{parcel.trackingId||'—'}}<template v-if="parcel.requestedOnly"> · ID {{parcel._id}}</template></small></div></div>
     <span class="status-chip" :data-tone="stateTone(parcel)">{{status(parcel)}}</span>
    </header>
    <div v-if="!parcel.requestedOnly&&!parcel.statusOnly" class="bill-details">
     <div class="bill-person"><small>{{l({lo:'ຜູ້ຮັບ',th:'ผู้รับ',en:'Recipient'})}}</small><strong>{{parcel.receiverName||'—'}}</strong><span>{{parcel.receiverPhone||'—'}}</span><small v-if="receiptDate(parcel)&&parcel.itemStatus!=='REQUESTED'&&parcel.itemStatus!=='LOCKED'">{{l({lo:'ສາຂາຮັບ',th:'สาขารับ',en:'Branch received'})}} {{receiptDate(parcel)}}</small></div>
     <div class="bill-route"><div><small>{{l({lo:'ຕົ້ນທາງ',th:'ต้นทาง',en:'Origin'})}}</small><strong>{{parcel.originBranchId?.branch_name||'—'}}</strong></div><v-icon icon="mdi-arrow-right" size="18"/><div><small>{{l({lo:'ປາຍທາງ',th:'ปลายทาง',en:'Destination'})}}</small><strong>{{parcel.destBranchId?.branch_name||'—'}}</strong></div></div>
     <div class="bill-cost"><div><small>{{tr("COD ຕາມບິນ","COD ตามบิล","Original bill COD")}}</small><strong class="cod-value">{{cod(parcel)}}</strong></div><div><small>{{l({lo:'ຄ່າບໍລິການ',th:'ค่าบริการ',en:'Carrier fee'})}}</small><strong>{{money(parcel.packagePrice)}}</strong></div></div>
    </div>
    <small v-else class="limited-copy">{{l({lo:'ຂໍ້ມູນບິນບໍ່ຄົບ; ລໍ Sync ໃໝ່',th:'ข้อมูลบิลไม่ครบ รอซิงค์ใหม่',en:'Limited carrier evidence; refresh to retrieve details.'})}}</small>
    <footer class="bill-footer">
     <details class="bill-evidence"><summary>{{sourceLabel(parcel)}}</summary><span class="link-state" :data-linked="!!parcel.linkedOrderId"><v-icon :icon="parcel.linkedOrderId?'mdi-link-variant':'mdi-link-variant-off'" size="16"/>{{parcel.linkedOrderId?l({lo:'ເຊື່ອມ Order ແລ້ວ',th:'เชื่อมออเดอร์แล้ว',en:'Linked to order'}):l({lo:'ຍັງບໍ່ເຊື່ອມ Order',th:'ยังไม่เชื่อมออเดอร์',en:'Unlinked'})}}<template v-if="parcel.linkedOrderNumber"> · {{parcel.linkedOrderNumber}}</template></span><small v-if="!parcel.requestedOnly&&!parcel.statusOnly&&String(parcel.isCod)==='1'">{{parcel.isSummary===1?l({lo:'ສະຫຼຸບ COD ແລ້ວ · ຍັງບໍ່ກວດເງິນເຂົ້າ',th:'สรุป COD แล้ว · ยังไม่ตรวจเงินเข้า',en:'COD summarized · transfer unverified'}):l({lo:'COD ຍັງບໍ່ຢືນຢັນຮັບເງິນ',th:'COD ยังไม่ยืนยันเงินเข้า',en:'COD remittance unverified'})}}<template v-if="parcel.status_pay_by_bank"> · {{parcel.status_pay_by_bank}}</template></small><small v-if="parcel.billNumber&&String(parcel.billNumber)!=='0'">{{l({lo:'ເລກອ້າງອີງຂົນສົ່ງ',th:'เลขอ้างอิงขนส่ง',en:'Carrier reference'})}} {{parcel.billNumber}}</small></details>
     <div class="bill-actions">
      <input v-if="canPrintParcel(parcel)" v-model="labelSelection" type="checkbox" :value="parcel.trackingId" :disabled="labelSelection.length>=100&&!labelSelection.includes(parcel.trackingId)" :aria-label="'Select label '+parcel.trackingId"/>
      <v-btn v-if="carrierBillLink(parcel)" variant="text" size="small" prepend-icon="mdi-file-document-outline" :href="carrierBillLink(parcel)" target="_blank" rel="noopener noreferrer">{{l({lo:'ເບິ່ງບິນ',th:'ดูบิล',en:'View bill'})}}</v-btn>
      <v-btn v-if="parcel.linkedOrderId" variant="tonal" color="primary" size="small" :to="{path:'/orders',query:{order:parcel.linkedOrderId}}">{{l({lo:'ເປີດ Order',th:'เปิดออเดอร์',en:'Open order'})}}</v-btn>
     </div>
    </footer>
   </article>
   <p v-if="!filtered.length" class="muted">{{l({lo:'ບໍ່ພົບບິນຕາມການຄົ້ນຫາ.',th:'ไม่พบบิลตามการค้นหา',en:'No matching bills.'})}}</p>
   <div v-if="filtered.length>pageSize" class="pagination"><v-btn variant="text" :disabled="page===1" @click="page--">{{l({lo:'ກ່ອນໜ້າ',th:'ก่อนหน้า',en:'Previous'})}}</v-btn>{{page}} / {{Math.ceil(filtered.length/pageSize)}}<v-btn variant="text" :disabled="page*pageSize>=filtered.length" @click="page++">{{l({lo:'ຕໍ່ໄປ',th:'ถัดไป',en:'Next'})}}</v-btn></div>
  </div>
  <p v-else-if="!busy&&!problem" class="sheet muted">{{l({lo:'ເລືອກວັນທີ ແລ້ວກົດ Sync ເພື່ອດຶງບິນ.',th:'เลือกวันที่แล้วกด Sync เพื่อดึงบิล',en:'Choose a date range and select Sync to retrieve bills.'})}}</p>
 </section>
</template>
<style scoped>
.carrier-inbox{display:grid;gap:16px;max-width:1200px;margin:auto;padding-bottom:24px}
.sheet{background:#fff;border:1px solid #dce2ea;border-radius:12px;padding:16px;min-width:0}
.intro{display:flex;align-items:flex-start;justify-content:space-between;gap:12px}.intro h2{font-size:18px;margin:0 0 4px}.intro p,.muted{color:#5c6878;font-size:13px;line-height:1.6}.range,.filters{display:grid;grid-template-columns:1fr 1fr;gap:12px;margin:12px 0}
label{display:grid;gap:5px;font-size:13px;min-width:0}input,select{width:100%;min-width:0;min-height:44px;border:1px solid #cbd5e1;border-radius:8px;padding:8px;background:#fff;font:inherit;color:inherit}input:focus,select:focus{outline:2px solid #0064e0;outline-offset:1px}
.counts{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));border-top:1px solid #e1e6ed;border-bottom:1px solid #e1e6ed;margin:12px 0}.counts div{display:grid;gap:6px;padding:12px 8px}.counts div+div{border-left:1px solid #e1e6ed}.counts span{font-size:12px;color:#5c6878}.counts strong{font-size:22px;font-variant-numeric:tabular-nums}
.provider-nav{display:flex;gap:8px;align-items:center;overflow-x:auto;padding-bottom:12px;margin-bottom:12px;border-bottom:1px solid #dce2ea}.provider-nav>*{display:flex;align-items:center;gap:6px;white-space:nowrap;min-height:44px;padding:8px 10px;border-radius:8px;font-size:13px;text-decoration:none;color:#435a78;background:#f5f7fa}.provider-active{color:#154a96!important;background:#e7f1ff!important;font-weight:700}.provider-nav a:focus-visible{outline:2px solid #1968c6;outline-offset:-2px}
.bill-source-tag{font-size:12px;font-weight:600;color:#536780}.bill-source-tag[data-source=packdee_booked]{color:#154a96}
.bill-list{padding:16px}
.bill-lanes{display:flex;gap:6px;overflow-x:auto;scrollbar-width:thin;border-bottom:1px solid #dce2ea;padding-bottom:8px;margin-bottom:12px}
.bill-lanes button{display:flex;align-items:center;gap:8px;white-space:nowrap;flex:1 0 auto;justify-content:center;min-height:48px;padding:8px 14px;border:1px solid transparent;border-radius:8px;font-size:14px;font-weight:600;color:#536780;background:#f3f6fa}
.bill-lanes button strong{font-size:12px;font-variant-numeric:tabular-nums;padding:3px 6px;border-radius:5px;background:#e4eaf2}
.bill-lanes button[aria-pressed=true]{background:#e7f1ff;border-color:#a9ceff;color:#154a96}
.bill-lanes button[aria-pressed=true] strong{background:#cfe3ff;color:#154a96}
.bill-lanes button:focus-visible{outline:2px solid #1968c6;outline-offset:-2px}
.bill-list .filters{grid-template-columns:minmax(0,1fr) minmax(0,1fr) minmax(0,1.5fr) minmax(0,1fr)}
.bill{display:grid;gap:12px;padding:16px 0;border-bottom:1px solid #dce2ea;overflow-wrap:anywhere;min-width:0}
.bill:last-of-type{border-bottom:0}
.bill-head,.bill-identity,.bill-footer,.bill-actions{display:flex;align-items:center;gap:12px;min-width:0}
.bill-head,.bill-footer{justify-content:space-between}
.bill-identity{flex:1;align-items:flex-start}.parcel-icon{color:#2459a5;background:#e9f1fa;border-radius:10px;padding:10px;box-sizing:content-box;flex:none}
.bill-title,.bill-person,.bill-route>div,.bill-cost>div,.bill-evidence{display:grid;gap:4px;min-width:0}
.bill-title strong{font-size:15px;line-height:1.45}.bill small,.limited-copy{font-size:12px;color:#536780;line-height:1.5}
.status-chip{font-size:12px;font-weight:700;padding:6px 9px;border-radius:6px;max-width:44%;text-align:center;line-height:1.5;background:#f1f3f6;color:#44546a}
.status-chip[data-tone=pending]{background:#fff3d2;color:#875600}.status-chip[data-tone=success]{background:#e1f5e9;color:#17663b}.status-chip[data-tone=transit]{background:#e6f0ff;color:#2058a4}.status-chip[data-tone=return]{background:#fee8e7;color:#a02f2b}
.bill-details{display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1.7fr) minmax(0,1fr);align-items:start;gap:16px;padding-left:52px;font-size:13px}
.bill-route{display:grid;grid-template-columns:minmax(0,1fr) 18px minmax(0,1fr);gap:8px;align-items:center;color:#41536b}
.bill-cost{display:grid;gap:8px;text-align:right;font-variant-numeric:tabular-nums}.cod-value{font-size:16px;color:#17663b}
.bill-footer{margin-left:52px;padding-top:10px;border-top:1px solid #edf0f4;flex-wrap:wrap}
.bill-actions{gap:4px;flex-wrap:wrap}.bill-actions .v-btn{white-space:normal;min-height:44px}.bill-actions .v-btn:deep(.v-btn__content){white-space:normal}
.link-state{display:flex;gap:4px;align-items:center;font-size:13px;color:#536780}.link-state[data-linked=true]{color:#17663b}
.confirm-link{display:flex;align-items:center;gap:10px;margin:12px 0}.confirm-link input{width:20px;height:20px;min-height:20px}.pagination{display:flex;align-items:center;justify-content:center;gap:8px;margin-top:12px}
@media(max-width:850px){.bill-list .filters{grid-template-columns:repeat(2,minmax(0,1fr))}.bill-details{grid-template-columns:minmax(0,1fr) minmax(0,1fr)}.bill-route{grid-column:1/-1;grid-row:2}.bill-footer{margin-left:0}.bill-details{padding-left:0}}
@media(max-width:639px){.intro{flex-wrap:wrap}.sheet{padding:12px}.bill-lanes{margin-inline:-4px}.bill-lanes button{padding:8px 10px}.bill-head{align-items:flex-start;gap:8px}.parcel-icon{padding:7px}.bill-details{gap:10px}.bill-title strong{font-size:14px}.bill-actions{width:100%;justify-content:flex-end}.counts div{padding:8px 5px}.counts strong{font-size:20px}}
.adopt-fields{display:grid;gap:12px;margin:12px 0 0;padding:0;border:0;min-width:0}
.adopt-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}
.adopt-line{min-width:0;border:1px solid #dce2ea;border-radius:8px;padding:0 8px 8px}
.adopt-line-head,.adopt-total{display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap}
.adopt-line-head .v-btn{min-width:44px;min-height:44px}.adopt-total{margin:0;padding:8px 0;border-top:1px solid #dce2ea}
.adopt-fields .confirm-link{margin:0}.adopt-fields .confirm-link input{flex:none}.adopt-error{color:#ae2222}
.bill-cost .v-btn{height:auto;min-height:44px;white-space:normal;text-align:start}.bill-cost .v-btn :deep(.v-btn__content){white-space:normal}
@media(max-width:380px){.adopt-grid input,.adopt-grid select{font-size:16px}}
.bill-list .bill{padding:12px;margin:8px 0;border:1px solid var(--color-border-subtle);border-radius:10px;background:var(--color-surface);gap:8px}.bill-list .bill:last-of-type{border:1px solid var(--color-border-subtle)}.bill-lanes button[aria-pressed=true]{background:var(--color-primary);border-color:var(--color-primary);color:white}.bill-lanes button[aria-pressed=true] strong{background:rgba(255,255,255,.18);color:white}.bill .bill-evidence summary{min-height:44px;display:flex;align-items:center;cursor:pointer;color:var(--color-text-secondary);font-size:13px}.bill .bill-evidence summary::after{content:'▾';padding-left:8px}.bill .bill-evidence[open]{display:grid}.bill .bill-footer{padding-top:4px}.bill .parcel-icon{border-radius:50%}.bill .bill-cost{display:flex;flex-wrap:wrap;gap:8px 16px;text-align:left}.bill .bill-cost>div{display:flex;align-items:baseline;gap:6px}.bill .cod-value{font-size:15px}.bill .bill-details{gap:8px}.bill .bill-person{display:flex;flex-wrap:wrap;gap:5px 8px}.bill .bill-person small:first-child{display:none}@media(max-width:639px){.bill .bill-details{display:grid;grid-template-columns:1fr;gap:8px;padding-left:0}.bill .bill-footer{margin-left:0}.bill .bill-route{gap:6px}.bill .bill-actions{gap:2px}.bill .bill-actions .v-btn{font-size:13px}}
.carrier-tools{padding:12px}.carrier-tools .intro{display:flex;justify-content:space-between;align-items:center;gap:8px;margin:8px 0;flex-wrap:nowrap}.carrier-tools .intro h2{font-size:17px;margin:0}.carrier-period summary,.carrier-summary summary,.carrier-advanced summary{min-height:44px;display:flex;align-items:center;gap:8px;color:var(--color-text-secondary);font-size:13px;cursor:pointer;list-style:none}.carrier-period summary .v-icon:last-child{margin-left:auto}.carrier-period summary::-webkit-details-marker,.carrier-advanced summary::-webkit-details-marker{display:none}.carrier-summary .counts{margin:8px 0}.carrier-tools .muted{font-size:12px;margin:4px 0}.carrier-search label{display:grid;gap:3px;font-size:13px;color:var(--color-text-secondary)}.carrier-search input{min-height:44px;width:100%;border:1px solid var(--color-border);border-radius:8px;padding:8px;font-size:16px;min-width:0}.carrier-advanced .filters{padding:8px 0}.carrier-inbox .sheet.bill-list{padding:12px}.carrier-inbox .bill-lanes{margin-bottom:8px}.carrier-inbox .provider-nav{padding-bottom:4px}.carrier-inbox .bill .bill-details{padding-left:0}.carrier-inbox .bill-footer{margin-left:0}
</style>
