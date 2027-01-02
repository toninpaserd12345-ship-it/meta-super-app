<script setup lang="ts">
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { detailHistoryMarker, detailHistoryBack } from '~/config/navigation'
import type { AutomationFlow, ItemsResponse, Product, ProductVariant, Warehouse, WarehouseStock } from '~/types/automation'
import { useProductAdStrategy, type ProductAdStrategy } from '~/composables/useProductAdStrategy'
import { normalizeMediaFile } from '~/composables/useMediaUpload'
import { stockAdjustmentStorageKey, restoreStockAdjustment, clearRejectedStockAdjustment, validStockMovementQuantity, stockMovementMode, type PendingStockAdjustment } from '~/utils/stock-adjustment-retry'

definePageMeta({ middleware: 'auth' })

const { can, activeAccount, user } = useAuth()
const route=useRoute()
const productRouter=useRouter()
const { l } = useLocale()
if (!can('pages:read')) throw createError({ statusCode: 403, statusMessage: 'You do not have permission to view Products.' })

const [
  { data, pending, error, refresh },
  { data: automationData },
  { data: warehouseData },
] = await Promise.all([
  useApi<ItemsResponse<Product>>('/proxy/api/v1/products'),
  useApi<ItemsResponse<AutomationFlow>>('/proxy/api/v1/automations'),
  useApi<ItemsResponse<Warehouse>>('/proxy/api/v1/warehouses'),
])

const products = computed(() => data.value?.items || [])
const canCatalogWrite = computed(() => can('pages:connect') && data.value?.warehouseRestricted === false)
const canStrategy = computed(()=> canCatalogWrite.value && can('analytics:read'))
const automations = computed(() => automationData.value?.items || [])
const warehouses = computed(() => (warehouseData.value?.items || []).filter(w=>w.isActive))
const setupRequested=computed(()=>route.query.stock==='uncounted')
const setupWarehouse=computed(()=>setupRequested.value&&typeof route.query.stockLocation==='string'?warehouses.value.find(w=>w.id===route.query.stockLocation):undefined)
const setupLoading=ref(false),setupLoaded=ref(false),setupError=ref(false)
const setupConfigured=shallowRef<string[]>([])
let setupEpoch=0
async function loadSetupStock(){
 const w=setupWarehouse.value,workspace=activeAccount.value?.id,epoch=++setupEpoch
 setupLoaded.value=false;setupError.value=false;setupConfigured.value=[]
 if(!setupRequested.value)return
 if(!w||!workspace){setupError.value=true;return}
 setupLoading.value=true
 try{const r=await $fetch<ItemsResponse<WarehouseStock>>('/api/proxy/api/v1/warehouses/'+encodeURIComponent(w.id)+'/stock',{headers:{'X-Packdee-Workspace':workspace},retry:0})
 if(epoch===setupEpoch&&workspace===activeAccount.value?.id){setupConfigured.value=(r.items||[]).map(row=>row.productId);setupLoaded.value=true}}
 catch{if(epoch===setupEpoch)setupError.value=true}
 finally{if(epoch===setupEpoch)setupLoading.value=false}
}
watch([setupRequested,setupWarehouse],()=>{if(import.meta.client)void loadSetupStock()})
const setupRemaining=computed(()=>setupLoaded.value?products.value.filter(p=>p.status==='active'&&!setupConfigured.value.includes(p.id)).length:0)

const dialog = ref(false)
const saving = ref(false)
const uploading = ref(false)
const notice = ref('')
const noticeType = ref<'success' | 'error'>('success')
const fullImageModalUrl = ref('')
const fullImageModalOpen = ref(false)

function viewFullProductImage(url: string) {
  if (!url) return
  fullImageModalUrl.value = url
  fullImageModalOpen.value = true
}

const form = reactive<Product & { code?: string; salePrice: number | null; cost: number | null; quantity: number | null; currency: string; packagingCost: number | null; shippingCostStore: number | null; targetProfit: number | null }>({
  id: '',
  code: '',
  name: '',
  price: '',
  salePrice: null,
  cost: null,
  packagingCost: null,
  shippingCostStore: null,
  targetProfit: null,
  quantity: 0,
  currency: 'LAK',
  description: '',
  imageUrl: '',
  barcode: '',
  category: '',
  unit: 'ຊິ້ນ',
  weight: null,
    packageLengthCm:null,packageWidthCm:null,packageHeightCm:null,
  minStock: null,
  status: 'active',
  galleryUrls: '',
  colors: '',
  sizes: '',
  variants: '',
})

const variantsList = ref<ProductVariant[]>([])
const variantStructureLocked = ref(false)
const existingVariantKeys=ref<string[]>([])
const variantRowLocked=(v:ProductVariant)=>existingVariantKeys.value.includes(skuKey(v))&&Number(v.quantity??0)>0
const canAppendVariant=computed(()=>!variantStructureLocked.value||existingVariantKeys.value.length>0)
const optionalNumber = (value: unknown) => String(value ?? '').trim() === '' ? null : Number(value)
const validProductPrice = computed(() => {
  const value = optionalNumber(form.salePrice)
  return value !== null ? Number.isFinite(value) && value >= 0 : !!form.id && !!String(form.price ?? '').trim()
})

const deleteDialog = ref(false)
const deleting = ref(false)
const productToDelete = ref<Product | null>(null)

// Stock per warehouse dialog
const stockDialog = ref(false)
const stockLoading = ref(false)
const stockError = ref(false)
const stockSaving = ref(false)
const selectedProductForStock = ref<Product | null>(null)
const currentProductStocks = ref<WarehouseStock[]>([])
const stockForm = reactive<{
  warehouseId: string
  quantity: number|null
  alertThreshold: number
}>({
  warehouseId: '',
  quantity: 0,
  alertThreshold: 5,
})

const stockReason=ref<'received'|'damaged'|'count'>('received')
const stockNote=ref('')
const stockSKU=ref('')
const stockCounts=ref<Record<string,number|null>>({})
const pendingAdjustment=ref<Record<string,unknown>>()
const storedAdjustment=shallowRef<PendingStockAdjustment|null>(null)
function readStoredAdjustment(){
 const workspace=activeAccount.value?.id,actor=user.value?.id
 if(!workspace||actor==null||!import.meta.client)return
 try{storedAdjustment.value=restoreStockAdjustment(sessionStorage.getItem(stockAdjustmentStorageKey(workspace,String(actor))),workspace,String(actor))}catch{storedAdjustment.value=null}
}
function persistAdjustment(p:PendingStockAdjustment){try{sessionStorage.setItem(stockAdjustmentStorageKey(p.workspace,p.actor),JSON.stringify(p));storedAdjustment.value=p;return true}catch{return false}}
function clearAdjustment(p:PendingStockAdjustment){try{sessionStorage.removeItem(stockAdjustmentStorageKey(p.workspace,p.actor))}catch{};storedAdjustment.value=null;pendingAdjustment.value=undefined;adjustmentKey=''}
function resumeAdjustment(){const p=products.value.find(v=>v.id===storedAdjustment.value?.productId);if(p)void openWarehouseStock(p)}

const adjustmentLocked=computed(()=>stockSaving.value||!!pendingAdjustment.value)
const stockHistory=ref<{id:string;reason:string;sku?:string;delta:number;balance:number;note?:string;createdAt:string}[]>([])
let adjustmentKey=''
let stockLoadGeneration=0
const skuKey=(v:{color:string;size:string})=>JSON.stringify([v.color==='-'?'':v.color,v.size==='-'?'':v.size])
const stockVariants=computed<ProductVariant[]>(()=>{try{return JSON.parse(selectedProductForStock.value?.variants||'[]')}catch{return []}})
const currentLocation=computed(()=>currentProductStocks.value.find(s=>s.warehouseId===stockForm.warehouseId))
const allocation=computed<Record<string,number>>(()=>{try{const row=currentLocation.value;if(row?.skuStock)return JSON.parse(row.skuStock);if(row?.quantity&&currentProductStocks.value.filter(s=>s.quantity>0).length===1&&stockVariants.value.reduce((n,v)=>n+v.quantity,0)===row.quantity)return Object.fromEntries(stockVariants.value.map(v=>[skuKey(v),v.quantity]));return {}}catch{return {}}})
function changeStockReason(reason:'received'|'damaged'|'count'){
 if(adjustmentLocked.value)return
 stockReason.value=reason;stockForm.quantity=reason==='count'?null:0
 stockCounts.value=Object.fromEntries(stockVariants.value.map(v=>[skuKey(v),null]))
 stockBaseline=stockSnapshot()
}
function resetStockAdjustment(){
 pendingAdjustment.value=undefined;adjustmentKey=''
 stockReason.value=stockMovementMode(!!currentLocation.value,stockVariants.value.length>0,!!currentLocation.value?.quantity,Object.keys(allocation.value).length>0)
 stockNote.value='';stockSKU.value=stockVariants.value[0]?skuKey(stockVariants.value[0]):'';stockForm.quantity=stockReason.value==='count'?null:0
 stockCounts.value=Object.fromEntries(stockVariants.value.map(v=>[skuKey(v),null]))
}
const availableAllocation=computed<Record<string,number>>(()=>{try{return JSON.parse(currentLocation.value?.availableSkuStock||'{}')}catch{return {}}})
const variantEntries=computed(()=>stockVariants.value.map(v=>({color:v.color,size:v.size,quantity:stockCounts.value[skuKey(v)]===null||String(stockCounts.value[skuKey(v)]??'')===''?null:stockCounts.value[skuKey(v)]})))
const movementTotal=computed(()=>variantEntries.value.reduce((n,v)=>n+(Number(v.quantity)||0),0))
const canAdjust=computed(()=>{
 if(pendingAdjustment.value)return !stockSaving.value
 if(!stockForm.warehouseId||stockSaving.value||stockLoading.value||stockError.value)return false
 if(stockReason.value!=='received'&&!stockNote.value.trim())return false
 if(stockVariants.value.length){
  const counts=variantEntries.value
  if(stockReason.value!=='count'&&(currentLocation.value?.quantity??0)>0&&!Object.keys(allocation.value).length)return false
  if(stockReason.value==='count')return counts.every(v=>validStockMovementQuantity(v.quantity,'count'))
  return movementTotal.value>0&&counts.every(v=>v.quantity==null||validStockMovementQuantity(v.quantity,stockReason.value,availableAllocation.value[skuKey(v)]??allocation.value[skuKey(v)]??0,true))
 }
 return validStockMovementQuantity(stockForm.quantity,stockReason.value,currentLocation.value?.availableQuantity??currentLocation.value?.quantity??0)
})
function auditLines(raw?:string){
 try{const d=JSON.parse(raw||'{}');if(Array.isArray(d.lines))return d.lines.map((x:any)=>{let label='';try{label=JSON.parse(x.sku||'[]').filter(Boolean).join(' · ')}catch{};return {label:label||'SKU',before:x.before,after:x.after,delta:x.delta}})}catch{}
 return []
}
watch(()=>activeAccount.value?.id,()=>{stockLoadGeneration++;stockDialog.value=false;selectedProductForStock.value=null;currentProductStocks.value=[];pendingAdjustment.value=undefined;adjustmentKey='';storedAdjustment.value=null;readStoredAdjustment();void loadSetupStock()})
async function refreshStockHistory(){
 const product=selectedProductForStock.value?.id,workspace=activeAccount.value?.id
 if(!product||!workspace)return
 try{
  const r=await $fetch<ItemsResponse<typeof stockHistory.value[number]>>('/api/proxy/api/v1/products/'+product+'/stock/history',{headers:{'X-Packdee-Workspace':workspace}})
  if(product===selectedProductForStock.value?.id&&workspace===activeAccount.value?.id)stockHistory.value=r.items||[]
 }catch{if(product===selectedProductForStock.value?.id&&workspace===activeAccount.value?.id)stockHistory.value=[]}
}
// Product detail modal
const detailDialog = ref(false)
const shareDialog = ref(false)
const shareProduct = shallowRef<Product|null>(null)
const shareEditor=ref<{canLeave:()=>boolean}|null>(null)
function openProductShare(product: Product){if(canCatalogWrite.value)void openProductPanel('share:'+product.id)}
const selectedProductForDetail = ref<Product | null>(null)
// The detail is a real history entry. Browser Back/Forward must close/reopen
// it without leaving the catalog or losing the current list position.
let openedProductId=''
let detailRequest=0
const productDetailScope=()=>activeAccount.value?.id&&user.value?.id!=null?activeAccount.value.id+':'+user.value.id:''
watch([()=>route.query.product,products],([id,list])=>{
  if(typeof id!=='string'){
    if(openedProductId){openedProductId='';detailRequest++;detailDialog.value=false;selectedProductForDetail.value=null}
    return
  }
  const product=list.find(p=>p.id===id)
  if(product&&openedProductId!==id){openedProductId=id;void showProductDetail(product)}
  else if(!product&&openedProductId){openedProductId='';detailRequest++;detailDialog.value=false;selectedProductForDetail.value=null}
},{immediate:true})
watch(detailDialog,open=>{
  const current=productRouter.currentRoute.value
  if(open||!openedProductId||current.path!=='/products'||current.query.product!==openedProductId)return
  const id=openedProductId;openedProductId='';detailRequest++
  const state=productRouter.options.history.state
  if(detailHistoryBack(state.packdeeProductDetail,state.back,productDetailScope(),id,current.fullPath)){productRouter.back();return}
  const query={...current.query};delete query.product
  void productRouter.replace({path:current.path,query})
})

// Product Ad Strategy modal
const { productStrategies, loadStrategies, getStrategy, setStrategy, autoCalculate } = useProductAdStrategy()
const strategyDialog = ref(false)
const strategySaving = ref(false)
const selectedProductForStrategy = ref<Product | null>(null)
const strategyForm = reactive<ProductAdStrategy>({
  productId: '',
  enabled: true,
  targetCost: null,
  grossMargin: null,
  scaleMinPurchases: 3,
  scaleMaxCPA: null,
  scaleMaxDailyBudgetCap: null,
  stopMinSpend: null,
})

const fileInput = ref<HTMLInputElement>()
const searchQuery = ref('')
const productCategory=ref('all')
useListViewMemory('products',()=>({search:searchQuery.value,category:productCategory.value}),state=>{searchQuery.value=state.search;productCategory.value=state.category})
const categoryOptions=computed(()=>[{value:'all',label:l({lo:'ທຸກໝວດ',th:'ทุกหมวด',en:'All categories'})},...[...new Set(products.value.map(p=>p.category).filter((c):c is string=>!!c))].sort().map(c=>({value:c,label:c}))])
const copiedCodeId = ref<string | null>(null)

const filteredProducts = computed(() => {
  const q = searchQuery.value.trim().toLowerCase()
  const rows=products.value.filter(p=>(!setupRequested.value||(setupLoaded.value&&p.status==='active'&&!setupConfigured.value.includes(p.id)))&&(productCategory.value==='all'||p.category===productCategory.value))
  if (!q) return rows
  return rows.filter((p) =>
    p.name.toLowerCase().includes(q) ||
    (p.code && p.code.toLowerCase().includes(q)) ||
    (p.barcode && p.barcode.toLowerCase().includes(q)) ||
    (p.category && p.category.toLowerCase().includes(q)) ||
    String(p.price ?? p.salePrice ?? '').toLowerCase().includes(q) ||
    (p.description && p.description.toLowerCase().includes(q))
  )
})

async function copyCode(code: string, id: string) {
  try { await navigator.clipboard.writeText(`#${code}`) } catch {
    noticeType.value = 'error'; notice.value = `Could not copy #${code}. Select and copy the code manually.`; return
  }
  copiedCodeId.value = id
  noticeType.value = 'success'
  notice.value = l({
    lo: `ຄັດລອກໂຄ້ດ #${code} ແລ້ວ! ພິມໃນແຊັດໄດ້ທັນທີ`,
    th: `คัดลอกโค้ด #${code} แล้ว! พิมพ์ในแชทได้ทันที`,
    en: `Copied #${code}! Type this in chat to reply instantly.`,
  })
  setTimeout(() => {
    copiedCodeId.value = null
    notice.value = ''
  }, 3000)
}

function showCreate() {
  if (!canCatalogWrite.value) return
  Object.assign(form, {
    id: '',
    code: '',
    name: '',
    price: '',
    salePrice: null,
    cost: null,
    packagingCost: null,
    shippingCostStore: null,
    targetProfit: null,
    quantity: 0,
    currency: 'LAK',
    description: '',
    imageUrl: '',
    barcode: '',
    category: '',
    unit: 'ຊິ້ນ',
    weight: null,
    packageLengthCm:null,packageWidthCm:null,packageHeightCm:null,
    minStock: null,
    status: 'active',
    galleryUrls: '',
    colors: '',
    sizes: '',
    variants: '',
  })
  variantsList.value = []
  variantStructureLocked.value = false
  existingVariantKeys.value=[]
  editorBaseline=editorSnapshot()
  dialog.value = true
}

function showEdit(product: Product) {
  if (!canCatalogWrite.value) return
  Object.assign(
    form,
    {
      salePrice: null,
      cost: null,
      packagingCost: null,
      shippingCostStore: null,
      targetProfit: null,
      quantity: null,
      currency: 'LAK',
      barcode: '',
      category: '',
      unit: 'ຊິ້ນ',
      weight: null,
    packageLengthCm:null,packageWidthCm:null,packageHeightCm:null,
      minStock: null,
      status: 'active',
      galleryUrls: '',
      colors: '',
      sizes: '',
      variants: '',
    },
    product
  )
  try {
    variantsList.value = product.variants ? JSON.parse(product.variants) : []
  } catch {
    variantsList.value = []
  }
  variantStructureLocked.value = Number(product.quantity ?? 0) > 0 || variantsList.value.some(v => Number(v.quantity ?? 0) > 0)
  existingVariantKeys.value=variantsList.value.map(skuKey)
  editorBaseline=editorSnapshot()
  dialog.value = true
}

function generateVariants() {
  if (!canAppendVariant.value) return
  const split = (value?: string) => [...new Set((value || '').split(',').map(s => s.trim()).filter(s => s && s !== '-'))]
  let colors = split(form.colors)
  let sizes = split(form.sizes)
  if (!colors.length && !sizes.length) return
  if (!colors.length) colors = [...new Set(variantsList.value.filter(v=>!v.disabled).map(v=>v.color).filter(v=>v&&v!=='-'))]
  if (!sizes.length) sizes = [...new Set(variantsList.value.filter(v=>!v.disabled).map(v=>v.size).filter(v=>v&&v!=='-'))]
  const key = (color: string, size: string) => JSON.stringify([color === '-' ? '' : String(color ?? '').trim(), size === '-' ? '' : String(size ?? '').trim()])
  const existing = new Set(variantsList.value.map(v => key(v.color, v.size)))
  const nextList = [...variantsList.value]
  for (const color of colors.length ? colors : ['-']) {
    for (const size of sizes.length ? sizes : ['-']) {
      const k = key(color, size)
      if (existing.has(k)) continue
      nextList.push({ color, size, quantity: 0, sku: form.code ? [form.code, color, size].filter(x => x !== '-').join('-') : '', price: form.salePrice ?? undefined })
      existing.add(k)
    }
  }
  variantsList.value = nextList
  syncVariants()
}

function addCustomVariant() {
  if (!canAppendVariant.value) return
  variantsList.value.push({
    color: '',
    size: '',
    quantity: 0,
    sku: '',
    price: form.salePrice ?? undefined,
  })
  syncVariants()
}

function removeVariant(index: number) {
  const row=variantsList.value[index]
  if (!row||variantRowLocked(row)) return
  variantsList.value.splice(index, 1)
  syncVariants()
}

function syncVariants() {
  form.variants = variantsList.value.length ? JSON.stringify(variantsList.value) : ''
  if (variantsList.value.length > 0) {
    form.quantity = variantsList.value.reduce((sum, v) => sum + (Number(v.quantity) || 0), 0)
  }
}

function parseProductVariants(jsonStr?: string): ProductVariant[] {
  if (!jsonStr) return []
  try {
    const rows=JSON.parse(jsonStr)
    return Array.isArray(rows)?rows.filter(row=>row&&typeof row==='object'&&typeof row.color==='string'&&typeof row.size==='string'):[]
  } catch {
    return []
  }
}

function catalogVariantOverview(p:Product){
 const variants=parseProductVariants(p.variants)
 const valid=p.quantity!=null&&Number.isFinite(p.quantity)&&variants.every(v=>Number.isInteger(v.quantity)&&v.quantity>=0)&&variants.reduce((n,v)=>n+v.quantity,0)===p.quantity
 return variants.map(v=>({color:v.color,size:v.size,disabled:v.disabled,quantity:!setupRequested.value&&valid?v.quantity:null}))
}
function catalogPrice(p:Product){
 const prices=parseProductVariants(p.variants).filter(v=>!v.disabled).map(v=>v.price??p.salePrice).filter((v):v is number=>typeof v==='number'&&Number.isFinite(v)&&v>=0)
 if(!prices.length)return p.salePrice!=null?formatAmount(p.salePrice,p.currency):p.price
 const min=Math.min(...prices),max=Math.max(...prices)
 return min===max?formatAmount(min,p.currency):`${min.toLocaleString('en-US')}–${max.toLocaleString('en-US')} ${p.currency||'LAK'}`
}

const productAutomations = (productId: string) => automations.value.filter((item) => item.productId === productId)

function requestDelete(product: Product) {
  if (!canCatalogWrite.value) return
  productToDelete.value = product
  deleteDialog.value = true
}

async function deleteProduct() {
  if (!productToDelete.value || deleting.value || !canCatalogWrite.value || productAutomations(productToDelete.value.id).length) return
  deleting.value = true
  notice.value = ''
  try {
    await $fetch(`/api/proxy/api/v1/products/${productToDelete.value.id}`, { method: 'DELETE' })
    noticeType.value = 'success'
    notice.value = l({ lo: `ລຶບ “${productToDelete.value.name}” ແລ້ວ`, th: `ลบ “${productToDelete.value.name}” แล้ว`, en: `Deleted “${productToDelete.value.name}”.` })
    deleteDialog.value = false
    clearApiCache('/proxy/api/v1/products')
    await refresh()
  } catch (error) {
    noticeType.value = 'error'
    notice.value = errorMessage(error, l({ lo: 'ລຶບສິນຄ້າບໍ່ສຳເລັດ', th: 'ไม่สามารถลบสินค้าได้', en: 'Unable to delete the product.' }))
  } finally {
    deleting.value = false
    if (!deleteDialog.value) productToDelete.value = null
  }
}

function errorMessage(error: unknown, fallback: string) {
  const value = error as { data?: { error?: string | { message?: string }; message?: string }; statusMessage?: string }
  const upstream = value.data?.error
  return (typeof upstream === 'string' ? upstream : upstream?.message) || value.data?.message || value.statusMessage || fallback
}

async function uploadProductImage(event: Event) {
  const input = event.target as HTMLInputElement
  if (!input.files?.length) return
  const rawFile = input.files[0]
  if (!rawFile) return
  uploading.value = true
  notice.value = ''
  try {
    const file = await normalizeMediaFile(rawFile)
    const formData = new FormData()
    formData.append('file', file)
    formData.append('folder', 'products')
    const result = await $fetch<{ url: string }>('/api/proxy/api/v1/storage/upload', { method: 'POST', body: formData })
    form.imageUrl = result.url
  } catch (err) {
    noticeType.value = 'error'
    notice.value = errorMessage(err, l({ lo: 'ອັບໂຫຼດຮູບບໍ່ສຳເລັດ ກະລຸນາລອງໃໝ່', th: 'อัปโหลดรูปไม่สำเร็จ โปรดลองอีกครั้ง', en: 'Failed to upload image. Please try again.' }))
  } finally {
    uploading.value = false
    input.value = ''
  }
}

async function saveProduct() {
  if (saving.value || uploading.value || !canCatalogWrite.value || !form.name.trim() || !validProductPrice.value) return
  const numeric = [form.salePrice,form.cost,form.packagingCost,form.shippingCostStore,form.targetProfit,form.weight,form.minStock].map(optionalNumber)
  if (numeric.some(v => v !== null && (!Number.isFinite(v) || v < 0)) || (numeric[6] !== null && !Number.isInteger(numeric[6]))) {
    noticeType.value='error';notice.value=l({lo:'ກວດລາຄາ, ຕົ້ນທຶນ ແລະຈຳນວນອີກຄັ້ງ',th:'ตรวจสอบราคา ต้นทุน และจำนวนอีกครั้ง',en:'Check prices, costs and quantities.'});return
  }
  const dims=[form.packageLengthCm,form.packageWidthCm,form.packageHeightCm].map(x=>String(x??'').trim()===''?null:Number(x))
  if(dims.some(x=>x!==null) && !dims.every(x=>typeof x==='number'&&Number.isFinite(x)&&x>0&&x<=350)){
    noticeType.value='error';notice.value=l({lo:'ໃສ່ຂະໜາດຫໍ່ທັງ 3 ຄ່າ ຫຼືປະຫວ່າງໄວ້',th:'กรอกขนาดทั้งสามค่าหรือเว้นทั้งหมด',en:'Enter all three dimensions or leave all blank.'});return
  }
  saving.value = true
  notice.value = ''
  try {
    const wasNew=!form.id
    const saved=await $fetch<{item:Product}>('/api/proxy/api/v1/products', {
      method: 'POST',
      body: {
        id: form.id || undefined,
        code: form.code?.trim() || undefined,
        name: form.name.trim(),
        price: form.price.trim() || `${numeric[0]} ${form.currency}`,
        salePrice: numeric[0],
        cost: numeric[1],
        packagingCost: numeric[2],
        shippingCostStore: numeric[3],
        targetProfit: numeric[4],
        quantity: form.quantity,
        currency: form.currency.trim().toUpperCase() || 'LAK',
        description: form.description.trim(),
        imageUrl: form.imageUrl?.trim() || undefined,
        barcode: form.barcode?.trim() || undefined,
        category: form.category?.trim() || undefined,
        unit: form.unit?.trim() || undefined,
        weight: numeric[5],
        packageLengthCm:dims[0],packageWidthCm:dims[1],packageHeightCm:dims[2],
        minStock: numeric[6],
        status: form.status || 'active',
        galleryUrls: form.galleryUrls?.trim() || undefined,
        colors: form.colors?.trim() || undefined,
        sizes: form.sizes?.trim() || undefined,
        variants: variantsList.value.length ? JSON.stringify(variantsList.value) : undefined,
      },
    })
    editorBaseline=editorSnapshot()
    noticeType.value = 'success'
    notice.value = form.id
      ? l({ lo: 'ອັບເດດສິນຄ້າແລ້ວ', th: 'อัปเดตสินค้าแล้ว', en: 'Product updated.' })
      : l({ lo: 'ສ້າງສິນຄ້າແລ້ວ · ເພີ່ມ Stock ເພື່ອຂາຍ', th: 'สร้างสินค้าแล้ว · เพิ่มสต็อกเพื่อขาย', en: 'Product created. Add stock before selling.' })
    clearApiCache('/proxy/api/v1/products')
    await refresh()
    saving.value=false
    if(wasNew&&saved.item)await openProductPanel('stock:'+saved.item.id,true)
    else closeProductPanel()
  } catch (error) {
    noticeType.value = 'error'
    notice.value = errorMessage(error, l({ lo: 'ບັນທຶກສິນຄ້າບໍ່ສຳເລັດ', th: 'บันทึกสินค้าไม่สำเร็จ', en: 'Unable to save the product.' }))
  } finally {
    saving.value = false
  }
}

// Warehouse Stocks modal functions
async function showWarehouseStock(product: Product, preferredWarehouse?:string) {
  const waiting=storedAdjustment.value
  if(waiting&&waiting.productId!==product.id){noticeType.value='error';notice.value=l({lo:'ກວດລາຍການ Stock ຄ້າງກ່ອນ',th:'ตรวจรายการสต็อกค้างก่อน',en:'Resolve the pending stock movement first.'});return}
  const generation=++stockLoadGeneration
  const workspace=activeAccount.value?.id||''
  selectedProductForStock.value = product
  stockDialog.value = true
  notice.value = ''
  stockError.value = false
  stockHistory.value=[]
  currentProductStocks.value = []
  stockLoading.value = true
  try {
    const res = await $fetch<ItemsResponse<WarehouseStock>>(`/api/proxy/api/v1/products/${product.id}/stock`,{retry:0,headers:{'X-Packdee-Workspace':workspace}})
    if(generation!==stockLoadGeneration||workspace!==activeAccount.value?.id)return
    currentProductStocks.value = res.items || []
    const defaultWh = warehouses.value.find(w=>w.id===(waiting?.body.warehouseId||preferredWarehouse||setupWarehouse.value?.id))||warehouses.value.find((w) => w.isDefault) || warehouses.value[0]
    stockForm.warehouseId = defaultWh ? defaultWh.id : ''
    const current = currentProductStocks.value.find((s) => s.warehouseId === stockForm.warehouseId)
    stockForm.quantity = current ? current.quantity : 0
    stockForm.alertThreshold = current ? current.alertThreshold : 5
    resetStockAdjustment()
    if(waiting){pendingAdjustment.value=waiting.body;adjustmentKey=waiting.body.requestKey;stockReason.value=waiting.body.reason;stockNote.value=String(waiting.body.note||'');stockForm.quantity=typeof waiting.body.quantity==='number'?waiting.body.quantity:null;stockCounts.value=Object.fromEntries((Array.isArray(waiting.body.counts)?waiting.body.counts:[]).map((v:any)=>[skuKey(v),v.quantity]))}
    stockBaseline=stockSnapshot()
    await refreshStockHistory()
  } catch (err) {
    if(generation!==stockLoadGeneration)return
    if(waiting){pendingAdjustment.value=waiting.body;adjustmentKey=waiting.body.requestKey}
    stockError.value = true
    noticeType.value = 'error'
    notice.value = errorMessage(err, l({ lo: 'ໂຫຼດສະຕ໋ອກສິນຄ້າບໍ່ສຳເລັດ', th: 'โหลดสต็อกสินค้าไม่สำเร็จ', en: 'Failed to load product stock.' }))
  } finally {
    if(generation===stockLoadGeneration)stockLoading.value = false
  }
}

function onWarehouseSelectChanged() {
  const current = currentProductStocks.value.find((s) => s.warehouseId === stockForm.warehouseId)
  stockForm.quantity = current ? current.quantity : 0
  stockForm.alertThreshold = current ? current.alertThreshold : 5
  resetStockAdjustment()
  stockBaseline=stockSnapshot()
}

async function resolveStockAdjustment(){
 const waiting=storedAdjustment.value
 if(!pendingAdjustment.value||!waiting||stockSaving.value)return
 await refreshStockHistory()
 if(waiting!==storedAdjustment.value||waiting.workspace!==activeAccount.value?.id||waiting.actor!==String(user.value?.id))return
 if(stockHistory.value.some(m=>m.id===waiting.body.requestKey)){
   const p=selectedProductForStock.value
   const location=waiting.body.warehouseId
   clearAdjustment(waiting)
   if(p){await refresh();await openWarehouseStock(products.value.find(x=>x.id===p.id)||p,location)}
   if(setupRequested.value)await loadSetupStock()
   noticeType.value='success';notice.value=l({lo:'ພົບລາຍການ Stock ທີ່ບັນທຶກແລ້ວ',th:'พบรายการสต็อกที่บันทึกแล้ว',en:'Stock movement confirmed'})
 }else{
   noticeType.value='error';notice.value=l({lo:'ຍັງບໍ່ພົບຜົນ ລອງລາຍການເດີມຄືນ',th:'ยังไม่พบผล ลองรายการเดิม',en:'Movement not confirmed; retry the same request'})
 }
}
async function saveWarehouseStock() {
  const workspace=activeAccount.value?.id,actor=user.value?.id,product=selectedProductForStock.value
  if(!workspace||actor==null||!product||!can('pages:connect')||!canAdjust.value||stockSaving.value)return
  const existing=!!storedAdjustment.value
  const body=storedAdjustment.value?.body??{requestKey:crypto.randomUUID(),warehouseId:stockForm.warehouseId,reason:stockReason.value,note:stockNote.value.trim(),quantity:stockVariants.value.length?0:Number(stockForm.quantity),color:'',size:'',counts:stockVariants.value.length?variantEntries.value.filter(v=>stockReason.value==='count'||(v.quantity??0)>0).map(v=>({...v,quantity:Number(v.quantity)})):[]}
  const waiting=storedAdjustment.value??{workspace,actor:String(actor),productId:product.id,body}
  if(waiting.workspace!==workspace||waiting.actor!==String(actor)||waiting.productId!==product.id)return
  if(!persistAdjustment(waiting)){noticeType.value='error';notice.value=l({lo:'ເກັບ Request Key ບໍ່ໄດ້. ຍັງບໍ່ສົ່ງລາຍການ.',th:'เก็บรหัสคำขอไม่ได้ ยังไม่ส่งรายการ',en:'Unable to retain retry key. No movement submitted.'});return}
  adjustmentKey=body.requestKey;pendingAdjustment.value=body;stockSaving.value=true
  try{
    await $fetch('/api/proxy/api/v1/products/'+encodeURIComponent(product.id)+'/stock/adjust',{method:'POST',retry:0,headers:{'X-Packdee-Workspace':workspace},body})
  }catch(e:any){
    if(workspace!==activeAccount.value?.id||String(actor)!==String(user.value?.id))return
    if(clearRejectedStockAdjustment(e?.statusCode||e?.response?.status,existing)){clearAdjustment(waiting);stockError.value=true}
    noticeType.value='error';notice.value=storedAdjustment.value?l({lo:'ຍັງບໍ່ຢືນຢັນຜົນ ລອງລາຍການເດີມ',th:'ยังไม่ยืนยันผล ลองรายการเดิม',en:'Result unconfirmed. Retry the same movement.'}):errorMessage(e,l({lo:'ລາຍການບໍ່ຜ່ານ. ໂຫຼດ Stock ຄືນ.',th:'รายการไม่ผ่าน โหลดสต็อกใหม่',en:'Movement rejected. Reload stock.'}))
    stockSaving.value=false;return
  }
  if(workspace!==activeAccount.value?.id||String(actor)!==String(user.value?.id))return
  // POST succeeded. Clear the operation BEFORE reading anything else: a read
  // failure must never turn a confirmed movement into a new write.
  clearAdjustment(waiting)
  stockSaving.value=false;stockLoading.value=true;stockError.value=true
  noticeType.value='success';notice.value=l({lo:'ບັນທຶກ Stock ແລ້ວ; ກຳລັງໂຫຼດຍອດຄືນ',th:'บันทึกสต็อกแล้ว กำลังโหลดข้อมูลใหม่',en:'Stock movement saved. Refreshing balances.'})
  try{
    clearApiCache('/proxy/api/v1/products')
    await refresh()
    if(workspace!==activeAccount.value?.id||String(actor)!==String(user.value?.id))return
    await openWarehouseStock(products.value.find(p=>p.id===product.id)||product,body.warehouseId)
    if(setupRequested.value)await loadSetupStock()
    if(stockError.value)throw new Error('Stock read failed')
    noticeType.value='success';notice.value=l({lo:'ບັນທຶກ Stock ສຳເລັດ',th:'บันทึกสต็อกสำเร็จ',en:'Stock movement saved.'})
  }catch{
    if(workspace!==activeAccount.value?.id||String(actor)!==String(user.value?.id))return
    stockError.value=true;stockLoading.value=false
    noticeType.value='error';notice.value=l({lo:'Stock ບັນທຶກແລ້ວ ແຕ່ໂຫຼດຍອດບໍ່ໄດ້. ກົດ Reload ຢ່າບັນທຶກຊ້ຳ.',th:'บันทึกสต็อกแล้ว แต่โหลดไม่สำเร็จ กด Reload อย่าบันทึกซ้ำ',en:'Movement saved, but balance refresh failed. Reload; do not record again.'})
  }
}

// Product Detail modal
async function openProductDetail(product: Product) {
  const current=productRouter.currentRoute.value
  if(current.query.product!==product.id){
    const failure=await productRouter.push({path:current.path,query:{...current.query,product:product.id},state:{packdeeProductDetail:detailHistoryMarker(productDetailScope(),product.id,current.fullPath)}})
    if(failure||productRouter.currentRoute.value.query.product!==product.id)return
  }
  if(openedProductId!==product.id||stockError.value){openedProductId=product.id;await showProductDetail(product)}
}
async function showProductDetail(product: Product) {
  const request=++detailRequest, workspace=activeAccount.value?.id
  selectedProductForDetail.value = product
  detailDialog.value = true
  stockError.value = false
  currentProductStocks.value = []
  stockLoading.value = true
  try {
    const res = await $fetch<ItemsResponse<WarehouseStock>>(`/api/proxy/api/v1/products/${product.id}/stock`,{headers:{'X-Packdee-Workspace':workspace||''},retry:0})
    if(request===detailRequest&&workspace===activeAccount.value?.id)currentProductStocks.value = res.items || []
  } catch {
    if(request===detailRequest){stockError.value = true;currentProductStocks.value = []}
  } finally {
    if(request===detailRequest)stockLoading.value = false
  }
}

const formatAmount = (value?: number | null, currency = 'LAK') =>
  value == null
    ? '—'
    : new Intl.NumberFormat(undefined, { style: 'currency', currency, maximumFractionDigits: 2 }).format(value)

const unitProfit = (product: Product) =>
  product.salePrice != null && product.cost != null ? product.salePrice - product.cost : undefined

onMounted(() => {
  loadStrategies();readStoredAdjustment();void loadSetupStock()
})

function getProductAdCount(productId: string): number {
  const flows = productAutomations(productId)
  return flows.reduce((sum, f) => sum + (f.targets?.length || 0), 0)
}

function openAdStrategy(product: Product) {
  if(!canStrategy.value)return
  selectedProductForStrategy.value = product
  loadStrategies()
  const existing = getStrategy(product.id)
  if (existing && existing.currency===product.currency) {
    Object.assign(strategyForm, {
      productId: product.id,
      enabled: existing.enabled ?? true,
      targetCost: existing.targetCost ?? null,
      grossMargin: existing.grossMargin ?? null,
      scaleMinPurchases: existing.scaleMinPurchases ?? 3,
      scaleMaxCPA: existing.scaleMaxCPA ?? null,
      scaleMaxDailyBudgetCap: existing.scaleMaxDailyBudgetCap ?? null,
      stopMinSpend: existing.stopMinSpend ?? null,
    })
  } else {
    const calculated = autoCalculate(product, product.currency || 'LAK')
    Object.assign(strategyForm, calculated)
  }
  strategyDialog.value = true
}

function autoCalcCurrentStrategy() {
  if (!selectedProductForStrategy.value||!canStrategy.value) return
  const calc = autoCalculate(selectedProductForStrategy.value, selectedProductForStrategy.value.currency || 'LAK')
  Object.assign(strategyForm, {...calc,enabled:strategyForm.enabled})
  noticeType.value = calc.grossMargin==null?'error':'success'
  notice.value = l({
    lo: calc.grossMargin==null?'ຂາດລາຄາ ຫຼືຕົ້ນທຶນຈິງ':'ຄິດ Margin ຈາກຕົ້ນທຶນສິນຄ້າ; ຍັງບໍ່ແມ່ນກຳໄລສຸດທິ',
    th: calc.grossMargin==null?'ขาดราคาหรือต้นทุนจริง':'คำนวณ Margin จากต้นทุนสินค้า ยังไม่ใช่กำไรสุทธิ',
    en: calc.grossMargin==null?'Missing recorded price or cost.':'Catalog gross margin only; not net profit.',
  })
}

function saveAdStrategy() {
  if (!selectedProductForStrategy.value||!canStrategy.value) return
  strategySaving.value = true
  try {
    setStrategy(selectedProductForStrategy.value.id, {
      currency: selectedProductForStrategy.value.currency,
      enabled: strategyForm.enabled,
      targetCost: strategyForm.targetCost != null && !isNaN(Number(strategyForm.targetCost)) ? Number(strategyForm.targetCost) : null,
      grossMargin: strategyForm.grossMargin != null && !isNaN(Number(strategyForm.grossMargin)) ? Number(strategyForm.grossMargin) : null,
      scaleMinPurchases: strategyForm.scaleMinPurchases != null && !isNaN(Number(strategyForm.scaleMinPurchases)) ? Number(strategyForm.scaleMinPurchases) : 3,
      scaleMaxCPA: strategyForm.scaleMaxCPA != null && !isNaN(Number(strategyForm.scaleMaxCPA)) ? Number(strategyForm.scaleMaxCPA) : null,
      scaleMaxDailyBudgetCap: strategyForm.scaleMaxDailyBudgetCap != null && !isNaN(Number(strategyForm.scaleMaxDailyBudgetCap)) ? Number(strategyForm.scaleMaxDailyBudgetCap) : null,
      stopMinSpend: strategyForm.stopMinSpend != null && !isNaN(Number(strategyForm.stopMinSpend)) ? Number(strategyForm.stopMinSpend) : null,
    })
    noticeType.value = 'success'
    notice.value = l({
      lo: `ບັນທຶກຍຸດທະສາດໂຄສະນາຂອງ “${selectedProductForStrategy.value.name}” ສຳເລັດແລ້ວ!`,
      th: `บันทึกยุทธศาสตร์โฆษณาของ “${selectedProductForStrategy.value.name}” สำเร็จแล้ว!`,
      en: `Saved ad strategy for “${selectedProductForStrategy.value.name}”!`,
    })
    strategyDialog.value = false
  } catch (err) {
    noticeType.value = 'error'
    notice.value = l({
      lo: 'ບັນທຶກຍຸດທະສາດບໍ່ສຳເລັດ',
      th: 'บันทึกยุทธศาสตร์ไม่สำเร็จ',
      en: 'Failed to save strategy',
    })
  } finally {
    strategySaving.value = false
  }
}

function resetAdStrategy() {
  if (!selectedProductForStrategy.value||!canStrategy.value) return
  setStrategy(selectedProductForStrategy.value.id, { enabled: false })
  strategyDialog.value = false
  noticeType.value = 'success'
  notice.value = l({
    lo: `ລ້າງຍຸດທະສາດສະເພາະຂອງ “${selectedProductForStrategy.value.name}” ແລ້ວ (ກັບໄປໃຊ້ຄ່າກາງ)`,
    th: `ล้างยุทธศาสตร์เฉพาะของ “${selectedProductForStrategy.value.name}” แล้ว (กลับไปใช้ค่ากลาง)`,
    en: `Reset custom strategy for “${selectedProductForStrategy.value.name}” to account default.`,
  })
}

function goToProductAds(productId: string) {
  strategyDialog.value = false
  navigateTo({ path: '/ads', query: { product: productId } })
}

let activeProductPanel=''
let editorBaseline=''
let stockBaseline=''
const editorSnapshot=()=>JSON.stringify([form,variantsList.value])
const stockSnapshot=()=>JSON.stringify([stockForm.quantity,stockCounts.value,stockNote.value])
const panelName=(value:unknown)=>typeof value==='string'?value:''
function permitPanelExit(){
 if(shareDialog.value&&shareEditor.value&&!shareEditor.value.canLeave())return false
 if(dialog.value&&(saving.value||uploading.value)||stockDialog.value&&adjustmentLocked.value)return false
 const changed=dialog.value&&editorSnapshot()!==editorBaseline || stockDialog.value&&!stockLoading.value&&!stockError.value&&stockSnapshot()!==stockBaseline
 return !changed || !import.meta.client || confirm(l({lo:'ອອກໂດຍບໍ່ບັນທຶກການແກ້ໄຂ?',th:'ออกโดยไม่บันทึกการแก้ไข?',en:'Leave without saving changes?'}))
}
onBeforeRouteUpdate((to,from)=>panelName(to.query.panel)===panelName(from.query.panel)||permitPanelExit())
onBeforeRouteLeave(()=>permitPanelExit())
async function openProductPanel(panel:string,replaceSaved=false){
 const current=productRouter.currentRoute.value
 if(current.query.panel===panel)return
 const state=productRouter.options.history.state
 const old=panelName(current.query.panel)
 const parent=replaceSaved&&detailHistoryBack(state.packdeeProductPanel,state.back,productDetailScope(),old,current.fullPath)
   ? String(state.back):current.fullPath
 const location={path:current.path,query:{...current.query,panel},state:{packdeeProductPanel:detailHistoryMarker(productDetailScope(),panel,parent)}}
 if(replaceSaved&&old)await productRouter.replace(location)
 else await productRouter.push(location)
}
function closeProductPanel(){
 const current=productRouter.currentRoute.value,panel=panelName(current.query.panel)
 if(!panel)return
 const state=productRouter.options.history.state
 if(detailHistoryBack(state.packdeeProductPanel,state.back,productDetailScope(),panel,current.fullPath)){productRouter.back();return}
 const query={...current.query};delete query.panel
 void productRouter.replace({path:current.path,query})
}
function openCreate(){if(canCatalogWrite.value)void openProductPanel('create')}
function openEdit(product:Product){if(canCatalogWrite.value)void openProductPanel('edit:'+product.id)}
const variantOnly=computed(()=>panelName(route.query.panel).startsWith('variants:'))
function openVariants(product:Product){if(canCatalogWrite.value)void openProductPanel('variants:'+product.id)}
async function openWarehouseStock(product:Product,preferredWarehouse?:string){
 if(storedAdjustment.value&&storedAdjustment.value.productId!==product.id){
  noticeType.value='error';notice.value=l({lo:'ກວດລາຍການ Stock ຄ້າງກ່ອນ',th:'ตรวจรายการสต็อกค้างก่อน',en:'Resolve the pending stock movement first.'});return
 }
 if(productRouter.currentRoute.value.query.panel==='stock:'+product.id){await showWarehouseStock(product,preferredWarehouse);return}
 await openProductPanel('stock:'+product.id)
}
watch([()=>route.query.panel,products,canCatalogWrite,pending],([raw,list,write,loading])=>{
 const panel=panelName(raw)
 if(panel===activeProductPanel||loading)return
 if(panel.startsWith('stock:')&&import.meta.client)readStoredAdjustment()
 const row=list.find(p=>p.id===panel.slice(panel.indexOf(':')+1))
 const allowed=panel==='create'&&write||(panel.startsWith('edit:')||panel.startsWith('variants:')||panel.startsWith('share:'))&&write&&!!row||panel.startsWith('stock:')&&!!row&&(!storedAdjustment.value||storedAdjustment.value.productId===row.id)
 // Clear stale or unauthorized panels without exposing another record.
 activeProductPanel=panel
 dialog.value=false;stockDialog.value=false;shareDialog.value=false;shareProduct.value=null;stockLoadGeneration++;selectedProductForStock.value=null
 if(!panel)return
 if(!allowed){closeProductPanel();return}
 if(panel==='create')showCreate()
 else if((panel.startsWith('edit:')||panel.startsWith('variants:'))&&row)showEdit(row)
 else if(panel.startsWith('stock:')&&row)void showWarehouseStock(row)
 else if(panel.startsWith('share:')&&row){shareProduct.value=row;shareDialog.value=true}
},{immediate:true})
</script>

<template>
  <div class="products-page">
    <AppPageHeader :title="l({ lo: 'ສິນຄ້າ', th: 'สินค้า', en: 'Products' })" :subtitle="l({ lo: 'ລາຄາ, SKU ແລະ Stock ຂອງຮ້ານ', th: 'ราคา SKU และสต็อกของร้าน', en: 'Prices, SKUs and stock.' })">

        <v-btn v-if="canCatalogWrite" color="primary" variant="flat" prepend-icon="mdi-plus" @click="openCreate">
          {{ l({ lo: 'ເພີ່ມສິນຄ້າ', th: 'เพิ่มสินค้า', en: 'Add product' }) }}
        </v-btn>
      </AppPageHeader>

    <v-alert v-if="notice" :type="noticeType" variant="tonal" closable class="mb-4" @click:close="notice = ''">
      {{ notice }}
    </v-alert>
    <v-alert v-if="error" type="error" variant="tonal" class="mb-4">
      {{ l({ lo: 'ໂຫຼດສິນຄ້າບໍ່ສຳເລັດ', th: 'โหลดสินค้าไม่สำเร็จ', en: 'Products could not be loaded.' }) }}
      <button class="inline-action" @click="refresh()">{{ l({ lo: 'ລອງໃໝ່', th: 'ลองอีกครั้ง', en: 'Try again' }) }}</button>
    </v-alert>

    <div v-if="storedAdjustment" class="stock-setup-banner" role="status"><div><strong>{{l({lo:'ມີລາຍການ Stock ລໍຢືນຢັນ',th:'มีรายการสต็อกรอยืนยัน',en:'Stock movement awaiting confirmation'})}}</strong><small>{{l({lo:'ລອງລາຍການເດີມ ຢ່າປັບຊ້ຳ',th:'ลองรายการเดิม อย่าปรับซ้ำ',en:'Resume the same movement, do not adjust twice.'})}}</small></div><v-btn color="primary" variant="text" @click="resumeAdjustment">{{l({lo:'ກວດລາຍການ',th:'ตรวจรายการ',en:'Resume'})}}</v-btn></div>
    <div v-if="setupRequested" class="stock-setup-banner"><div><strong>{{l({lo:'ສິນຄ້າຍັງບໍ່ນັບ Stock',th:'สินค้ายังไม่ได้นับสต็อก',en:'Uncounted stock'})}}</strong><small>{{setupWarehouse?.name||'—'}} · {{setupLoaded?setupRemaining:'—'}}</small></div><NuxtLink to="/products">{{l({lo:'ທຸກສິນຄ້າ',th:'สินค้าทั้งหมด',en:'All products'})}}</NuxtLink></div>
    <v-alert v-if="setupRequested&&setupError" type="error" variant="tonal">{{l({lo:'ກວດ Stock ຂອງສາງບໍ່ໄດ້',th:'ตรวจสต็อกคลังไม่ได้',en:'Could not verify location stock.'})}} <v-btn variant="text" @click="loadSetupStock">{{l({lo:'ລອງໃໝ່',th:'ลองใหม่',en:'Retry'})}}</v-btn></v-alert>
    <AppListControls v-model:search="searchQuery" v-model:filter="productCategory" :options="categoryOptions"
      :search-label="l({lo:'ຄົ້ນຫາສິນຄ້າ',th:'ค้นหาสินค้า',en:'Search products'})"/>

    <p v-if="!pending&&!error&&(!setupRequested||setupLoaded)" class="catalog-result" aria-live="polite">{{filteredProducts.length}} / {{products.length}} {{l({lo:'ສິນຄ້າ',th:'สินค้า',en:'products'})}}</p>
    <!-- Product Grid -->
    <section v-if="pending||(setupRequested&&!setupLoaded&&!setupError)" class="product-grid">
      <v-skeleton-loader v-for="index in 3" :key="index" type="card"/>
    </section>

    <section v-else-if="filteredProducts.length" class="packdee-record-list">
      <AppRecordRow v-for="product in filteredProducts" :key="product.id" :title="product.name"
        :image="product.imageUrl" icon="mdi-package-variant-closed"
        :subtitle="product.category || product.code"
        @open="openProductDetail(product)">
        <v-btn v-if="can('pages:connect')" class="catalog-stock-action" variant="text" size="small" prepend-icon="mdi-package-variant-closed" :aria-label="l({lo:'ຈັດການ Stock',th:'จัดการสต็อก',en:'Manage stock'})" @click.stop="openWarehouseStock(product)"><span class="catalog-stock-label">{{setupRequested?l({lo:'ນັບ Stock',th:'นับสต็อก',en:'Count stock'}):l({lo:'Stock',th:'สต็อก',en:'Stock'})}}</span></v-btn>
        <v-menu>
          <template #activator="{ props }"><v-btn v-bind="props" variant="text" icon="mdi-dots-vertical" aria-label="More"/></template>
          <v-list>
            <v-list-item v-if="canCatalogWrite" prepend-icon="mdi-link-variant" :title="l({lo:'Link ສິນຄ້າ',th:'ลิงก์สินค้า',en:'Product link'})" @click="openProductShare(product)"/>
            <v-list-item v-if="canCatalogWrite" prepend-icon="mdi-pencil-outline" :title="l({lo:'ແກ້ໄຂ',th:'แก้ไข',en:'Edit'})" @click="openEdit(product)"/>
            <v-list-item v-if="canCatalogWrite" prepend-icon="mdi-palette-swatch-outline" :title="l({lo:'ຈັດການສີ / ໄຊສ໌',th:'จัดการสี / ไซซ์',en:'Manage colors / sizes'})" @click="openVariants(product)"/>
            <v-list-item prepend-icon="mdi-warehouse" :title="l({lo:'ສະຕັອກຕາມສາງ',th:'สต็อกตามคลัง',en:'Warehouse stock'})" @click="openWarehouseStock(product)"/>
            <v-list-item v-if="canStrategy&&productAutomations(product.id).length" prepend-icon="mdi-lightning-bolt-outline" title="Automation" @click="openAdStrategy(product)"/>
            <v-list-item v-if="product.code" prepend-icon="mdi-content-copy" :title="'#' + product.code" @click="copyCode(product.code, product.id)"/>
            <v-list-item v-if="canCatalogWrite" prepend-icon="mdi-delete-outline" :title="l({lo:'ລຶບ',th:'ลบ',en:'Delete'})" @click="requestDelete(product)"/>
          </v-list>
        </v-menu>
        <template #facts>
          <AppRecordFacts :items="[
            { label: l({lo:'ລາຄາຂາຍ',th:'ราคาขาย',en:'Price'}), value: catalogPrice(product) },
            { label: setupRequested?l({lo:'Stock ສາງນີ້',th:'สต็อกคลังนี้',en:'Location stock'}):l({lo:'ຈຳນວນໃນລາຍການ',th:'จำนวนในทะเบียนสินค้า',en:'Catalog stock'}), value: data?.warehouseRestricted ? l({lo:'ເບິ່ງຕາມສາງ',th:'ดูตามคลัง',en:'See location stock'}) : setupRequested || product.quantity==null ? l({lo:'ຍັງບໍ່ນັບ',th:'ยังไม่นับ',en:'Not counted'}) : product.quantity },
          ]"/>
          <AppVariantOverview v-if="!setupRequested" :items="catalogVariantOverview(product)" :label="l({lo:'ສີ / ເບີ · ຈຳນວນໃນລາຍການ',th:'สี / ไซซ์ · จำนวนในทะเบียน',en:'Color / size · catalog quantity'})"/>
        </template>
      </AppRecordRow>
    </section>

    <section v-else-if="setupRequested&&setupLoaded&&!setupRemaining" class="empty-state"><h2>{{l({lo:'ນັບ Stock ຄົບແລ້ວ',th:'นับสต็อกครบแล้ว',en:'All active products counted'})}}</h2><NuxtLink to="/pos">{{l({lo:'ກັບ POS',th:'กลับ POS',en:'Back to POS'})}}</NuxtLink></section>
    <section v-else-if="!error&&!setupError" class="empty-state">
      <div><v-icon icon="mdi-package-variant-plus" size="30"/></div>
      <h2 v-if="searchQuery||productCategory!=='all'">{{l({lo:'ບໍ່ພົບສິນຄ້າ',th:'ไม่พบสินค้า',en:'No matching products'})}}</h2><h2 v-else>{{ l({ lo: 'ເພີ່ມສິນຄ້າທຳອິດ', th: 'เพิ่มสินค้าชิ้นแรก', en: 'Add the first product' }) }}</h2>
      <p v-if="!searchQuery&&productCategory==='all'">{{ l({ lo: 'ສິນຄ້າຈະເກັບຊື່, ລາຄາ, ຮູບ ແລະ ລາຍລະອຽດທີ່ໃຊ້ໃນຊຸດຂໍ້ຄວາມ ແລະ ການຂຶ້ນອໍເດີ', th: 'สินค้าจะเก็บชื่อ ราคา รูปภาพ และรายละเอียดที่ใช้ในชุดข้อความและการสร้างออเดอร์', en: 'A product provides the name, price, image and details used in replies and orders.' }) }}</p>
      <v-btn v-if="searchQuery||productCategory!=='all'" variant="outlined" @click="searchQuery='';productCategory='all'">{{l({lo:'ລ້າງຕົວກອງ',th:'ล้างตัวกรอง',en:'Clear filters'})}}</v-btn><v-btn v-else-if="canCatalogWrite" color="primary" prepend-icon="mdi-plus" @click="openCreate">
        {{ l({ lo: 'ເພີ່ມສິນຄ້າ', th: 'เพิ่มสินค้า', en: 'Add product' }) }}
      </v-btn>
    </section>

    <!-- Create / Edit Product Dialog -->
    <AppEditorDialog :model-value="dialog" :close-on-back="false" :persistent="saving||uploading" @update:model-value="value=>{if(!value)closeProductPanel()}" max-width="640" scrollable>
      <v-card class="dialog-card">
        <v-card-title class="dialog-title">
          {{ variantOnly ? l({lo:'ຈັດການສີ / ໄຊສ໌',th:'จัดการสี / ไซซ์',en:'Manage colors / sizes'}) : form.id ? l({ lo: 'ແກ້ໄຂສິນຄ້າ', th: 'แก้ไขสินค้า', en: 'Edit product' }) : l({ lo: 'ເພີ່ມສິນຄ້າໃໝ່', th: 'เพิ่มสินค้าใหม่', en: 'Add product' }) }}
        </v-card-title>
        <v-card-text class="form">
          <v-alert v-if="notice && noticeType === 'error'" type="error" variant="tonal" class="mb-3">{{ notice }}</v-alert>
          <div v-if="variantOnly" class="product-mini-bar mb-3"><strong>{{form.name}}</strong><small>{{l({lo:'Stock ລວມ',th:'สต็อกรวม',en:'Total stock'})}}: {{form.quantity??0}}</small></div>
          <template v-else>
          <h3 class="editor-section-title">{{l({lo:'ຂໍ້ມູນຂາຍ',th:'ข้อมูลการขาย',en:'Selling details'})}}</h3>
          <v-text-field v-model="form.name" :label="l({ lo: 'ຊື່ສິນຄ້າ *', th: 'ชื่อสินค้า *', en: 'Product name *' })" maxlength="120" counter class="mb-1"/>

          <div class="fields-2col mb-2">
            <v-text-field v-model="form.category" :label="l({ lo: 'ໝວດໝູ່ສິນຄ້າ', th: 'หมวดหมู่สินค้า', en: 'Category' })" placeholder="ເຄື່ອງສຳອາງ, ເສື້ອຜ້າ, ອາຫານເສີມ..." hide-details/>
            <v-text-field v-model="form.unit" :label="l({ lo: 'ຫົວໜ່ວຍ', th: 'หน่วยนับ', en: 'Unit' })" placeholder="ຊິ້ນ, ກ່ອງ, ຊຸດ, ແກ້ວ..." hide-details/>
          </div>

          <div class="money-grid mb-2">
            <NumericField :suffix="form.currency" :step="form.currency==='LAK'?1:0.01" v-model.number="form.salePrice"  min="0" :label="l({ lo: 'ລາຄາຂາຍ', th: 'ราคาขาย', en: 'Sale price' })" hide-details/>
            <v-text-field v-model="form.currency" :label="l({ lo: 'ສະກຸນເງິນ', th: 'สกุลเงิน', en: 'Currency' })" maxlength="8" hide-details/>
          </div>

          <div class="money-grid mb-2">
            <NumericField :suffix="form.currency" :step="form.currency==='LAK'?1:0.01" v-model.number="form.cost"  min="0" :label="l({ lo: 'ຕົ້ນທຶນຕໍ່ໜ່ວຍ', th: 'ต้นทุนต่อหน่วย', en: 'Cost per unit' })" hide-details/>
            <div class="text-caption">{{l({lo:'Stock ລວມ',th:'สต็อกรวม',en:'Total stock'})}}: {{form.quantity??0}} · {{l({lo:'ປັບຢູ່ໜ້າ Stock',th:'ปรับในหน้า Stock',en:'Managed in Stock'})}}</div>
          </div>

          </template>
          <!-- Variants Section (Colors & Sizes & Quantities) -->
          <details class="editor-section variant-builder-box" :open="variantOnly || variantsList.length>0 || !!form.colors || !!form.sizes">
            <summary>{{l({lo:'ສິນຄ້າມີຫຼາຍສີ / ໄຊສ໌',th:'สินค้ามีหลายสี / ไซส์',en:'Color and size variants'})}} <span v-if="variantsList.length">· {{variantsList.length}} SKU</span></summary>
            <p v-if="variantStructureLocked" class="text-body-2 mb-3">{{l({lo:'ເພີ່ມສີ/ໄຊສ໌ໃໝ່ໄດ້ໂດຍເລີ່ມ Stock 0. SKU ເກົ່າທີ່ມີ Stock ໃຫ້ປິດຂາຍ ແທນການລຶບ.',th:'เพิ่มไซซ์ใหม่ได้ เริ่มสต็อก 0; แก้ไซซ์ที่ไม่มีสต็อกได้ โดยเก็บ SKU เก่าเป็นปิดขาย',en:'Add new sizes or colors at zero stock. Close existing stocked SKUs instead of deleting them.'})}}</p>
            <div v-if="canAppendVariant" class="variant-builder-header mb-2">
              <strong><v-icon icon="mdi-palette-swatch-outline" size="16" class="mr-1 text-primary"/>{{ l({ lo: 'ຮູບແບບສິນຄ້າ: ສີ (Colors) & ເບີ (Sizes)', th: 'รูปแบบสินค้า: สี & เบอร์/ไซส์', en: 'Product Variants (Color & Size)' }) }}</strong>
              <p class="text-caption text-grey mb-0">{{ l({ lo: 'ໃສ່ຊື່ສີ ແລະ ເບີ ຂັ້ນດ້ວຍຈຸດຈຸລະພາກ (ເຊັ່ນ: ດຳ, ຂາວ, ແດງ ແລະ 38, 39, 40)', th: 'ใส่ชื่อสีและเบอร์ คั่นด้วยจุลภาค (เช่น ดำ, ขาว, แดง และ 38, 39, 40)', en: 'Enter colors and sizes separated by commas (e.g. Black, White and 38, 39, 40)' }) }}</p>
            </div>

            <div v-if="canAppendVariant" class="fields-2col mb-2">
              <v-text-field
                v-model="form.colors"
                :label="l({ lo: 'ລາຍການສີ (Colors)', th: 'รายการสี', en: 'Colors list' })"
                placeholder="ດຳ, ຂາວ, ແດງ, ຟ້າ..."
                density="compact"
                hide-details
              />
              <v-text-field
                v-model="form.sizes"
                :label="l({ lo: 'ລາຍການເບີ / ໄຊສ໌ (Sizes)', th: 'รายการเบอร์ / ไซส์', en: 'Sizes list' })"
                placeholder="38, 39, 40, 41 ຫຼື S, M, L, XL..."
                density="compact"
                hide-details
              />
            </div>

            <div v-if="canAppendVariant" class="variant-actions-bar mb-2">
              <v-btn
                size="small"
                variant="tonal"
                color="primary"
                prepend-icon="mdi-auto-fix"
                :disabled="!form.colors && !form.sizes"
                @click="generateVariants"
              >
                {{ l({ lo: 'ເພີ່ມ SKU ຕາມສີ × ໄຊສ໌', th: 'เพิ่ม SKU ตามสี × ไซส์', en: 'Add color × size options' }) }}
              </v-btn>
              <v-btn
                size="small"
                variant="outlined"
                prepend-icon="mdi-plus"
                @click="addCustomVariant"
              >
                {{ l({ lo: '+ ເພີ່ມແຖວເອງ', th: '+ เพิ่มแถวเอง', en: '+ Add Row' }) }}
              </v-btn>
            </div>

            <!-- Variant Matrix Table -->
            <div v-if="variantsList.length" class="variant-matrix-table">
              <div class="variant-table-header">
                <span>{{ l({ lo: 'ສີ', th: 'สี', en: 'Color' }) }}</span>
                <span>{{ l({ lo: 'ເບີ/ໄຊສ໌', th: 'เบอร์/ไซส์', en: 'Size' }) }}</span>
                <span>{{ l({ lo: 'ລາຄາ SKU', th: 'ราคา SKU', en: 'SKU price' }) }} · {{form.currency}}</span>
                <span>SKU</span>
                <span></span>
              </div>
              <div v-for="(v, idx) in variantsList" :key="idx" class="variant-table-row">
                <input v-model="v.color" :disabled="variantRowLocked(v)" type="text" class="variant-input" :aria-label="l({ lo: 'ສີ', th: 'สี', en: 'Color' })" :placeholder="l({ lo: 'ສີ', th: 'สี', en: 'Color' })" @input="syncVariants"/>
                <input v-model="v.size" :disabled="variantRowLocked(v)" type="text" class="variant-input" :aria-label="l({ lo: 'ເບີ', th: 'เบอร์', en: 'Size' })" :placeholder="l({ lo: 'ເບີ', th: 'เบอร์', en: 'Size' })" @input="syncVariants"/>
                <NumericInput :step="form.currency==='LAK'?1:0.01" placeholder="Price" v-model.number="v.price"  min="0" class="variant-input qty-box" :aria-label="l({lo:'ລາຄາ SKU',th:'ราคา SKU',en:'SKU price'})" @input="syncVariants"/>
                <input v-model="v.sku" type="text" class="variant-input" aria-label="SKU" placeholder="SKU" @input="syncVariants"/>
                <div class="variant-row-actions">
                  <button type="button" class="variant-sale-toggle" :class="{closed:v.disabled}" :aria-pressed="!!v.disabled" @click="v.disabled=!v.disabled;syncVariants()" :aria-label="v.disabled?l({lo:'ເປີດຂາຍ',th:'เปิดขาย',en:'Reopen sale'}):l({lo:'ປິດຂາຍ',th:'ปิดขาย',en:'Close sale'})">
                    <v-icon :icon="v.disabled?'mdi-pause-circle-outline':'mdi-check-circle-outline'" size="17"/>
                    {{v.disabled?l({lo:'ປິດ',th:'ปิด',en:'Closed'}):l({lo:'ຂາຍ',th:'ขาย',en:'Selling'})}}
                  </button>
                  <button v-if="!variantRowLocked(v)" type="button" class="btn-del-variant" @click="removeVariant(idx)" :title="l({ lo: 'ລຶບແຖວ', th: 'ลบแถว', en: 'Remove' })">
                    <v-icon icon="mdi-trash-can-outline" size="16"/>
                  </button>
                </div>
              </div>
              <div class="variant-table-footer">
                <small class="text-grey">
                  {{ l({ lo: 'ລວມສະຕ໋ອກທັງໝົດ:', th: 'รวมสต็อกทั้งหมด:', en: 'Total variant stock:' }) }}
                  <strong>{{ variantsList.reduce((acc, it) => acc + (Number(it.quantity) || 0), 0) }}</strong>
                  · {{l({lo:'ປັບຢູ່ໜ້າ Stock',th:'ปรับในหน้า Stock',en:'Managed in Stock'})}}
                </small>
              </div>
            </div>
          </details>

          <details v-if="!variantOnly" class="editor-section">
            <summary>{{l({lo:'ຮູບພາບ ແລະລາຍລະອຽດ',th:'รูปภาพและรายละเอียด',en:'Images & description'})}}</summary>
          <div class="image-upload-wrapper mb-3">
            <div
              class="image-preview"
              :class="{ 'cursor-pointer': !!form.imageUrl }"
              :style="form.imageUrl ? `background-image: url(${form.imageUrl})` : ''"
              @click="form.imageUrl && viewFullProductImage(form.imageUrl)"
            >
              <v-icon v-if="!form.imageUrl" icon="mdi-image-outline" size="32" color="grey"/>
              <v-progress-circular v-if="uploading" indeterminate color="primary" class="upload-loader"/>
              <div v-if="form.imageUrl" class="preview-hover-tag">
                <v-icon icon="mdi-magnify-plus" size="16" color="white" />
              </div>
            </div>
            <div class="upload-actions">
              <div class="d-flex align-center gap-2">
                <v-btn variant="outlined" size="small" prepend-icon="mdi-upload" :loading="uploading" @click="fileInput?.click()">
                  {{ l({ lo: 'ອັບໂຫຼດຮູບ', th: 'อัปโหลดรูป', en: 'Upload image' }) }}
                </v-btn>
                <v-btn v-if="form.imageUrl" variant="text" size="small" color="primary" prepend-icon="mdi-eye" @click="viewFullProductImage(form.imageUrl)">
                  {{ l({ lo: 'ເບິ່ງຮູບ', th: 'ดูรูป', en: 'View' }) }}
                </v-btn>
                <v-btn v-if="form.imageUrl" variant="text" size="small" color="error" icon="mdi-close" aria-label="Remove image" density="compact" @click="form.imageUrl = ''" />
              </div>
              <input ref="fileInput" type="file" accept="image/*, .jpg, .jpeg, .png, .webp, .gif, .heic, .heif" hidden :aria-label="l({ lo: 'ອັບໂຫຼດຮູບ', th: 'อัปโหลดรูป', en: 'Upload image' })" @change="uploadProductImage"/>
              <div class="text-caption text-grey mt-1">{{ l({ lo: 'ຫຼືວາງ URL ດ້ານລຸ່ມ', th: 'หรือวาง URL ด้านล่าง', en: 'Or paste a URL below:' }) }}</div>
            </div>
          </div>
          <v-text-field v-model="form.imageUrl" :label="l({ lo: 'URL ຮູບພາບ', th: 'URL รูปภาพ', en: 'Image URL' })" placeholder="https://..." hide-details class="mb-2"/>

          <v-textarea v-model="form.description" :label="l({ lo: 'ລາຍລະອຽດສິນຄ້າ', th: 'รายละเอียดสินค้า', en: 'Product details' })" rows="3" maxlength="1000" counter/>
          </details>
          <details v-if="!variantOnly" class="editor-section">
            <summary>{{l({lo:'ລະຫັດສິນຄ້າ / Barcode',th:'รหัสสินค้า / Barcode',en:'Product code / barcode'})}}</summary>
          <div class="fields-2col mb-2">
            <v-text-field v-model="form.code" :label="l({ lo: 'ລະຫັດສິນຄ້າ (Code)', th: 'รหัสสินค้า (Code)', en: 'Product Code' })" placeholder="P01" maxlength="50" hide-details/>
            <v-text-field v-model="form.barcode" :label="l({ lo: 'ບາໂຄ້ດ (Barcode)', th: 'บาร์โค้ด (Barcode)', en: 'Barcode' })" placeholder="885000000000" hide-details/>
          </div>

          </details>
          <details v-if="!variantOnly" class="editor-section"><summary>{{l({lo:'ຕົ້ນທຶນເພີ່ມ',th:'ต้นทุนเพิ่มเติม',en:'Additional costs'})}}</summary>
          <div class="fields-3col mb-2">
            <NumericField :step="form.currency==='LAK'?1:0.01" v-model.number="form.packagingCost"  min="0" :label="l({ lo: 'ຄ່າແພັກ/ໜ່ວຍ', th: 'ค่าแพ็ค/หน่วย', en: 'Packaging cost' })" :suffix="form.currency" hide-details/>
            <NumericField :step="form.currency==='LAK'?1:0.01" v-model.number="form.shippingCostStore"  min="0" :label="l({ lo: 'ຄ່າສົ່ງຮ້ານອອກ/ໜ່ວຍ', th: 'ค่าส่งร้านออก', en: 'Store shipping subsidy' })" :suffix="form.currency" hide-details/>
            <NumericField :step="form.currency==='LAK'?1:0.01" v-model.number="form.targetProfit"  min="0" :label="l({ lo: 'ເປົ້າກຳໄລ/ໜ່ວຍ', th: 'เป้ากำไร/หน่วย', en: 'Target profit' })" :suffix="form.currency" hide-details/>
          </div>

          </details>
          <details v-if="!variantOnly" class="editor-section">
            <summary>{{l({lo:'ຂະໜາດຫໍ່ສຳລັບຂົນສົ່ງ',th:'ขนาดแพ็กสำหรับขนส่ง',en:'Shipping presets'})}}</summary>
          <div class="fields-2col mb-2">
            <NumericField v-model.number="form.weight"  min="0" step="0.01" :label="l({ lo: 'ນ້ຳໜັກ (kg)', th: 'น้ำหนัก (kg)', en: 'Weight (kg)' })" hide-details/>

          </div>

          <p class="text-caption">{{l({lo:'ຂະໜາດຫໍ່ສິນຄ້າ 1 ອັນ (cm) · ແກ້ໄດ້ຕອນຝາກ',th:'ขนาดแพ็คสินค้า 1 ชิ้น (cm) · ปรับตอนฝากได้',en:'Default packed size per item (cm) · editable at shipping'})}}</p>
          <div class="fields-3col mb-2">
            <NumericField suffix="cm" v-model.number="form.packageLengthCm"  min="0.01" step="0.01" :label="l({lo:'ຍາວ',th:'ยาว',en:'Length'})" hide-details/>
            <NumericField suffix="cm" v-model.number="form.packageWidthCm"  min="0.01" step="0.01" :label="l({lo:'ກວ້າງ',th:'กว้าง',en:'Width'})" hide-details/>
            <NumericField suffix="cm" v-model.number="form.packageHeightCm"  min="0.01" step="0.01" :label="l({lo:'ສູງ',th:'สูง',en:'Height'})" hide-details/>
          </div>
          </details>
          <details v-if="!variantOnly" class="editor-section">
            <summary>{{l({lo:'ຄ່າແຈ້ງເຕືອນ Stock',th:'แจ้งเตือนสต็อก',en:'Stock alert'})}}</summary>
            <NumericField v-model.number="form.minStock"  min="0" step="1" :label="l({ lo: 'ແຈ້ງເຕືອນສະຕ໋ອກຂັ້ນຕ່ຳ', th: 'แจ้งเตือนสต็อกขั้นต่ำ', en: 'Min Stock Alert' })" hide-details/>
          </details>
          <details v-if="!variantOnly" class="editor-section">
            <summary>{{l({lo:'ລາຄາສະແດງໃນແຊັດ',th:'ราคาแสดงในแชท',en:'Chat display price'})}}</summary>
          <v-text-field
            v-model="form.price"
            :label="l({ lo: 'ລາຄາສຳລັບຂໍ້ຄວາມ (ບໍ່ບັງຄັບ)', th: 'ราคาที่แสดงในข้อความ (ไม่บังคับ)', en: 'Reply display price (optional)' })"
            :placeholder="form.salePrice == null ? '' : `${form.salePrice} ${form.currency}`"
            maxlength="60"
            counter
            class="mb-2"
          />

          </details>
        </v-card-text>
        <v-card-actions class="product-editor-actions">
          <v-btn variant="text" @click="closeProductPanel" :disabled="saving||uploading">{{ l({ lo: 'ຍົກເລີກ', th: 'ยกเลิก', en: 'Cancel' }) }}</v-btn>
          <v-spacer/>
          <v-btn
            color="primary"
            :loading="saving"
            :disabled="saving || uploading || !canCatalogWrite || !form.name.trim() || !validProductPrice"
            @click="saveProduct"
          >
            {{ variantOnly ? l({lo:'ບັນທຶກ SKU',th:'บันทึก SKU',en:'Save variants'}) : l({ lo: 'ບັນທຶກສິນຄ້າ', th: 'บันทึกสินค้า', en: 'Save product' }) }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </AppEditorDialog>

    <!-- Warehouse Stock Modal -->
    <AppEditorDialog :model-value="stockDialog" :close-on-back="false" @update:model-value="value=>{if(!value)closeProductPanel()}" scrollable max-width="540" :persistent="adjustmentLocked">
      <v-card class="dialog-card">
        <v-card-title class="dialog-title">
          <v-icon icon="mdi-warehouse" class="mr-2" color="indigo"/>
          {{ l({ lo: 'ຈັດການສະຕ໋ອກແຍກສາງ / ໜ້າຮ້ານ', th: 'จัดการสต็อกแยกคลัง / หน้าร้าน', en: 'Stock per Warehouse/Shop' }) }}
        </v-card-title>
        <v-card-text v-if="selectedProductForStock">
          <v-alert v-if="notice && noticeType === 'error'" type="error" class="mb-3" variant="tonal">{{ notice }}</v-alert>
          <div class="product-mini-bar mb-3">
            <strong class="text-primary">{{ selectedProductForStock.name }}</strong>
            <small v-if="selectedProductForStock.code">#{{ selectedProductForStock.code }}</small>
          </div>
          <v-btn v-if="canCatalogWrite" block variant="tonal" color="primary" prepend-icon="mdi-plus" class="mb-3" :disabled="adjustmentLocked" @click="openVariants(selectedProductForStock)">
            {{l({lo:'ເພີ່ມ / ຈັດການສີ ແລະ ໄຊສ໌',th:'เพิ่ม / จัดการสีและไซซ์',en:'Add / manage colors and sizes'})}}
          </v-btn>

          <div v-if="stockLoading" class="py-4 text-center">
            <v-progress-circular indeterminate color="primary"/>
          </div>

          <v-alert v-else-if="stockError" type="error" variant="tonal">Stock could not be loaded. <v-btn variant="text" @click="openWarehouseStock(selectedProductForStock)">Reload</v-btn><v-btn v-if="pendingAdjustment" variant="text" @click="saveWarehouseStock">{{l({lo:'ລອງລາຍການເດີມ',th:'ลองรายการเดิม',en:'Retry same movement'})}}</v-btn></v-alert>
          <v-alert v-else-if="!warehouses.length" type="info" variant="tonal">No warehouse available.</v-alert>
          <div v-else class="warehouse-stocks-list mb-4">
            <div v-for="w in warehouses" :key="w.id" class="stock-location-item">
              <div class="location-info">
                <v-icon :icon="w.type === 'shop' ? 'mdi-storefront' : 'mdi-warehouse'" size="16" class="mr-1"/>
                <strong>{{ w.name }}</strong>
                <span v-if="w.isDefault" class="badge-mini-def">Default</span>
              </div>
              <div class="location-qty">
                <span class="stock-number">
                  {{ currentProductStocks.find(s=>s.warehouseId===w.id)?.quantity ?? '—' }}
                </span>
                <small class="text-muted">{{ currentProductStocks.some(s=>s.warehouseId===w.id) ? selectedProductForStock.unit || 'ຊິ້ນ' : l({lo:'ຍັງບໍ່ນັບ',th:'ยังไม่ได้นับ',en:'Not counted'}) }}</small>
              </div>
            </div>
          </div>

          <!-- Adjust Stock Section -->
          <div v-if="!stockLoading && !stockError && warehouses.length && can('pages:connect')" class="adjust-box">
            <h4 class="mb-2">{{ l({ lo: 'ປັບຍອດສະຕ໋ອກໃນສາງ', th: 'ปรับยอดสต็อกในคลัง', en: 'Adjust Location Stock' }) }}</h4>
            <v-select
              v-model="stockForm.warehouseId" :disabled="adjustmentLocked"
              :items="warehouses"
              item-title="name"
              item-value="id"
              :label="l({ lo: 'ເລືອກສາງ/ໜ້າຮ້ານ', th: 'เลือกคลัง/หน้าร้าน', en: 'Select Location' })"
              density="compact"
              variant="outlined"
              class="mb-2"
              @update:model-value="onWarehouseSelectChanged"
            />
            <div class="stock-reasons">
              <v-btn v-for="reason in (['received','damaged','count'] as const)" :key="reason" :variant="stockReason===reason?'flat':'outlined'" :color="stockReason===reason?'primary':undefined" :disabled="adjustmentLocked" :aria-pressed="stockReason===reason" @click="changeStockReason(reason)">{{reason==='received'?l({lo:'ຮັບເຂົ້າ',th:'รับเข้า',en:'Receive'}):reason==='damaged'?l({lo:'ເຄື່ອງເສຍ',th:'สินค้าเสีย',en:'Damage'}):l({lo:'ນັບຈິງ',th:'นับจริง',en:'Count'})}}</v-btn>
            </div>
            <p class="text-caption mb-3">{{stockReason==='count'?l({lo:'ໃສ່ຈຳນວນທີ່ນັບໄດ້ຈິງ ແທນຍອດເກົ່າ. ໃສ່ 0 ຖ້າບໍ່ມີສິນຄ້າ.',th:'ใส่ยอดที่นับได้จริงแทนยอดเดิม ใส่ 0 หากไม่มีสินค้า',en:'Replace the old balance with the physical count. Enter 0 if empty.'}):stockReason==='received'?l({lo:'ໃສ່ຈຳນວນຮັບເຂົ້າເພີ່ມ ບໍ່ແມ່ນຍອດລວມ.',th:'ใส่จำนวนรับเพิ่ม ไม่ใช่ยอดรวม',en:'Enter the additional quantity received, not total stock.'}):l({lo:'ໃສ່ຈຳນວນເຄື່ອງເສຍທີ່ຈະຫັກອອກ.',th:'ใส่จำนวนสินค้าเสียที่จะหักออก',en:'Enter damaged units to deduct.'})}}</p>
            <v-alert v-if="stockVariants.length&&currentLocation?.quantity&&!Object.keys(allocation).length" type="warning" variant="tonal" class="mb-3">{{l({lo:'ກະລຸນານັບຈຳນວນທຸກ SKU ໃນສາງນີ້ກ່ອນຂາຍ',th:'นับทุก SKU ในคลังนี้ก่อนขาย',en:'Count every SKU in this location before selling.'})}}</v-alert>
            <div v-if="stockVariants.length" class="sku-stock-grid">
              <div class="sku-stock-row"><strong>SKU</strong><strong>{{l({lo:'ຄົງເຫຼືອ',th:'คงเหลือ',en:'On hand'})}}</strong><strong>{{stockReason==='count'?l({lo:'ນັບຈິງ',th:'นับจริง',en:'Counted'}):stockReason==='damaged'?l({lo:'ເສຍ',th:'เสีย',en:'Damage'}):l({lo:'ຮັບເຂົ້າ',th:'รับเข้า',en:'Receive'})}}</strong></div>
              <div v-for="v in stockVariants" :key="skuKey(v)" class="sku-stock-row">
               <div><strong>{{[v.color,v.size].filter(x=>x&&x!=='-').join(' · ')||'Standard'}}</strong><small>{{v.sku}} <span v-if="v.disabled" class="text-grey">· {{l({lo:'ປິດຂາຍ',th:'ปิดขาย',en:'Closed'})}}</span></small></div>
               <span>{{currentLocation?(allocation[skuKey(v)]??(currentLocation.quantity?'—':0)):'—'}}</span>
               <NumericInput v-model.number="stockCounts[skuKey(v)]" min="0" max="1000000" step="1" :disabled="adjustmentLocked" :aria-label="[v.sku,v.color,v.size].filter(Boolean).join(' · ')" :placeholder="stockReason==='count'?'—':'0'"/>
              </div>
              <div class="text-end text-caption mt-2">{{l({lo:'ລວມ',th:'รวม',en:'Total'})}}: {{movementTotal.toLocaleString()}}</div>
            </div>
            <NumericField v-else v-model.number="stockForm.quantity" min="0" max="1000000" step="1" :disabled="adjustmentLocked" :label="stockReason==='count'?l({lo:'ຈຳນວນທີ່ນັບໄດ້',th:'จำนวนที่นับได้',en:'Physical count'}):stockReason==='received'?l({lo:'ຈຳນວນຮັບເຂົ້າ',th:'จำนวนรับเข้า',en:'Quantity received'}):l({lo:'ຈຳນວນເຄື່ອງເສຍ',th:'จำนวนสินค้าเสีย',en:'Damaged quantity'})" density="compact" variant="outlined"/>
            <v-text-field v-model="stockNote" :disabled="adjustmentLocked" :label="l({lo:'ໝາຍເຫດ / ສາເຫດ',th:'หมายเหตุ / สาเหตุ',en:'Note / reason'})+(stockReason==='received'?'':' *')" :required="stockReason!=='received'" density="compact" variant="outlined"/>
            <v-btn color="primary" block :loading="stockSaving" :disabled="!canAdjust" @click="saveWarehouseStock">{{pendingAdjustment?l({lo:'ລອງລາຍການເດີມ',th:'ลองรายการเดิม',en:'Retry same movement'}):l({lo:'ບັນທຶກ Stock',th:'บันทึกสต็อก',en:'Save stock movement'})}}</v-btn>
            <v-btn v-if="pendingAdjustment" block variant="text" @click="resolveStockAdjustment">{{l({lo:'ກວດປະຫວັດກ່ອນ',th:'ตรวจประวัติก่อน',en:'Check movement history'})}}</v-btn>
            <details v-if="stockHistory.length" class="mt-3"><summary>{{l({lo:'ປະຫວັດການປັບ Stock',th:'ประวัติปรับสต็อก',en:'Stock adjustment history'})}}</summary><div v-for="m in stockHistory" :key="m.id" class="stock-location-item"><div><strong>{{m.reason}} · {{m.delta>0?'+':''}}{{m.delta}}</strong><small>{{m.note}} · {{new Date(m.createdAt).toLocaleString()}}</small><small v-for="(line,i) in auditLines(m.sku)" :key="i">{{line.label}}: {{line.before??'—'}} → {{line.after}}</small></div><span>{{m.balance}}</span></div></details>
          </div>
        </v-card-text>
        <v-card-actions>
          <v-spacer/>
          <v-btn color="primary" :disabled="adjustmentLocked" @click="closeProductPanel">{{ l({ lo: 'ປິດ', th: 'ปิด', en: 'Close' }) }}</v-btn>
        </v-card-actions>
      </v-card>
    </AppEditorDialog>

    <!-- Product Detail Modal -->
    <AppEditorDialog :model-value="shareDialog" :close-on-back="false" @update:model-value="value=>{if(!value)closeProductPanel()}" max-width="560">
      <v-card v-if="shareProduct">
        <v-card-title>{{l({lo:'Link ສິນຄ້າ',th:'ลิงก์สินค้า',en:'Product link'})}}</v-card-title>
        <v-card-text><ProductShareEditor v-if="shareDialog" ref="shareEditor" :key="shareProduct.id" :product="shareProduct" @close="closeProductPanel"/></v-card-text>
        <v-card-actions><v-spacer/><v-btn @click="closeProductPanel">{{l({lo:'ປິດ',th:'ปิด',en:'Close'})}}</v-btn></v-card-actions>
      </v-card>
    </AppEditorDialog>
    <AppEditorDialog :model-value="detailDialog&&!shareDialog" :close-on-back="false" @update:model-value="value=>{if(!shareDialog)detailDialog=value}" scrollable max-width="560">
      <v-card v-if="selectedProductForDetail" class="dialog-card">
        <v-card-title class="dialog-title">
          <v-icon icon="mdi-information-outline" class="mr-2" color="teal"/>
          {{ l({ lo: 'ລາຍລະອຽດສິນຄ້າ', th: 'รายละเอียดสินค้า', en: 'Product Details' }) }}
        </v-card-title>
        <v-card-text class="detail-body">
          <div class="detail-top-card">
            <div
              class="detail-img"
              :style="selectedProductForDetail.imageUrl ? `background-image: url(${selectedProductForDetail.imageUrl})` : ''"
            >
              <v-icon v-if="!selectedProductForDetail.imageUrl" icon="mdi-package-variant-closed" size="36"/>
            </div>
            <div class="detail-headings">
              <h3>{{ selectedProductForDetail.name }}</h3>
              <span class="detail-price-badge">
                {{ selectedProductForDetail.salePrice != null ? formatAmount(selectedProductForDetail.salePrice, selectedProductForDetail.currency) : selectedProductForDetail.price }}
              </span>
              <p v-if="selectedProductForDetail.code" class="text-caption text-muted">Code: #{{ selectedProductForDetail.code }}</p>
            </div>
          </div>

          <div class="detail-specs-grid mb-3">
            <div class="spec-cell">
              <small>{{ l({ lo: 'ບາໂຄ້ດ (Barcode)', th: 'บาร์โค้ด', en: 'Barcode' }) }}</small>
              <strong>{{ selectedProductForDetail.barcode || '—' }}</strong>
            </div>
            <div class="spec-cell">
              <small>{{ l({ lo: 'ໝວດໝູ່ (Category)', th: 'หมวดหมู่', en: 'Category' }) }}</small>
              <strong>{{ selectedProductForDetail.category || '—' }}</strong>
            </div>
            <div class="spec-cell">
              <small>{{ l({ lo: 'ຫົວໜ່ວຍ (Unit)', th: 'หน่วยนับ', en: 'Unit' }) }}</small>
              <strong>{{ selectedProductForDetail.unit || 'ຊິ້ນ' }}</strong>
            </div>
            <div class="spec-cell">
              <small>{{ l({ lo: 'ນ້ຳໜັກ (Weight)', th: 'น้ำหนัก', en: 'Weight' }) }}</small>
              <strong>{{ selectedProductForDetail.weight ? `${selectedProductForDetail.weight} kg` : '—' }}</strong>
            </div>
            <div class="spec-cell">
              <small>{{ l({ lo: 'ຕົ້ນທຶນ (Cost)', th: 'ต้นทุน', en: 'Cost' }) }}</small>
              <strong>{{ formatAmount(selectedProductForDetail.cost, selectedProductForDetail.currency) }}</strong>
            </div>
            <div class="spec-cell">
              <small>{{ l({ lo: 'ກຳໄລຕໍ່ໜ່ວຍ (Profit)', th: 'กำไรต่อหน่วย', en: 'Profit' }) }}</small>
              <strong>{{ formatAmount(unitProfit(selectedProductForDetail), selectedProductForDetail.currency) }}</strong>
            </div>
            <div v-if="selectedProductForDetail.colors" class="spec-cell">
              <small>{{ l({ lo: 'ສີທີ່ມີ (Colors)', th: 'สีที่มี', en: 'Colors' }) }}</small>
              <strong class="text-primary">{{ selectedProductForDetail.colors }}</strong>
            </div>
            <div v-if="selectedProductForDetail.sizes" class="spec-cell">
              <small>{{ l({ lo: 'ເບີ/ໄຊສ໌ (Sizes)', th: 'เบอร์/ไซส์', en: 'Sizes' }) }}</small>
              <strong class="text-primary">{{ selectedProductForDetail.sizes }}</strong>
            </div>
          </div>

          <!-- Variants matrix breakdown table -->
          <div v-if="parseProductVariants(selectedProductForDetail.variants).length" class="detail-variants-section mb-3">
            <h4 class="mb-2">
              <v-icon icon="mdi-layers-outline" size="16" class="mr-1 text-primary"/>
              {{ l({ lo: 'ລາຍລະອຽດສະຕ໋ອກຕາມ ສີ & ເບີ (Variants Stock)', th: 'รายละเอียดสต็อกตาม สี & เบอร์', en: 'Stock by Color & Size (Variants)' }) }}
            </h4>
            <div class="detail-variants-table">
              <div class="dvt-header">
                <span>{{ l({ lo: 'ສີ', th: 'สี', en: 'Color' }) }}</span>
                <span>{{ l({ lo: 'ເບີ/ໄຊສ໌', th: 'เบอร์/ไซส์', en: 'Size' }) }}</span>
                <span>{{ l({ lo: 'ຈຳນວນສະຕ໋ອກ', th: 'จำนวนสต็อก', en: 'Stock' }) }}</span>
                <span>SKU</span>
              </div>
              <div v-for="(v, vIdx) in parseProductVariants(selectedProductForDetail.variants)" :key="vIdx" class="dvt-row">
                <span class="dvt-color">
                  <span class="dot-swatch"></span>
                  {{ v.color || '—' }}
                </span>
                <span class="dvt-size">
                  <strong class="size-pill">{{ v.size || '—' }}</strong>
                </span>
                <span class="dvt-qty">
                  <span class="qty-badge" :class="{ 'zero-stock': (v.quantity || 0) <= 0 }">
                    {{ v.quantity || 0 }} {{ selectedProductForDetail.unit || 'ຊິ້ນ' }}
                  </span>
                </span>
                <span class="dvt-sku text-muted text-caption">{{ v.sku || '—' }}</span>
              </div>
            </div>
          </div>

          <!-- Stock per warehouse list -->
          <div class="detail-stocks-section mb-3">
            <h4 class="mb-2">{{ l({ lo: 'ສະຕ໋ອກສິນຄ້າແຍກຕາມສາງ / ໜ້າຮ້ານ', th: 'สต็อกสินค้าแยกตามคลัง / หน้าร้าน', en: 'Stock Breakdown by Location' }) }}</h4>
            <v-progress-linear v-if="stockLoading" indeterminate/>
            <v-alert v-else-if="stockError" type="error" variant="tonal">Stock could not be loaded. <v-btn variant="text" @click="openProductDetail(selectedProductForDetail)">Retry</v-btn></v-alert>
            <div v-else class="stocks-table-mini">
              <div v-for="w in warehouses" :key="w.id" class="stock-mini-row">
                <span>
                  <v-icon :icon="w.type === 'shop' ? 'mdi-storefront' : 'mdi-warehouse'" size="14" class="mr-1"/>
                  {{ w.name }}
                </span>
                <strong>
                  {{ currentProductStocks.find(s=>s.warehouseId===w.id)?.quantity ?? '—' }}
                  {{ selectedProductForDetail.unit || 'ຊິ້ນ' }}
                </strong>
              </div>
            </div>
          </div>

          <!-- Ad Strategy & Meta Ads section -->
          <div class="detail-strategy-section mb-3">
            <div class="d-flex align-center justify-space-between mb-2">
              <h4 class="mb-0">
                <v-icon icon="mdi-target-variant" size="16" class="mr-1 text-deep-purple"/>
                {{ l({ lo: 'ຍຸດທະສາດໂຄສະນາ & Meta Ads', th: 'ยุทธศาสตร์โฆษณา & Meta Ads', en: 'Ad Strategy & Meta Ads' }) }}
              </h4>
              <v-btn
                size="x-small"
                variant="tonal"
                color="deep-purple"
                prepend-icon="mdi-cog-outline"
                v-if="canStrategy" @click="openAdStrategy(selectedProductForDetail)"
              >
                {{ l({ lo: 'ຕັ້ງຄ່າຍຸດທະສາດ', th: 'ตั้งค่ายุทธศาสตร์', en: 'Configure Strategy' }) }}
              </v-btn>
            </div>

            <!-- Auto-Reply Flow integration info -->
            <div class="strategy-summary-card">
              <div class="ssc-flow-row">
                <div class="d-flex align-center">
                  <v-icon icon="mdi-robot-outline" size="18" class="mr-2 text-indigo" />
                  <div>
                    <div class="text-caption font-weight-bold">
                      {{ l({ lo: 'Auto-Reply Flow ທີ່ຜູກໄວ້:', th: 'Auto-Reply Flow ที่ผูกไว้:', en: 'Linked Auto-Reply Flows:' }) }}
                    </div>
                    <div v-if="productAutomations(selectedProductForDetail.id).length" class="text-caption text-indigo">
                      <span v-for="f in productAutomations(selectedProductForDetail.id)" :key="f.id" class="mr-2">
                         {{ f.name }} ({{ f.targets?.length || 0 }} ແອດ)
                      </span>
                    </div>
                    <div v-else class="text-caption text-muted">
                      {{ l({ lo: 'ຍັງບໍ່ທັນມີ Auto-Reply flow ຜູກກັບສິນຄ້ານີ້', th: 'ยังไม่มี Auto-Reply flow ผูกกับสินค้านี้', en: 'No auto-reply flow linked yet' }) }}
                    </div>
                  </div>
                </div>
                <v-btn
                  v-if="getProductAdCount(selectedProductForDetail.id) > 0"
                  size="x-small"
                  variant="outlined"
                  color="primary"
                  prepend-icon="mdi-bullhorn-outline"
                  @click="goToProductAds(selectedProductForDetail.id)"
                >
                  {{ l({ lo: 'ເບິ່ງແອດທັງໝົດ', th: 'ดูแอดทั้งหมด', en: 'View Linked Ads' }) }}
                </v-btn>
              </div>

              <!-- Metrics Breakdown -->
              <div v-if="canStrategy" class="ssc-metrics-grid mt-2">
                <div class="ssc-metric">
                  <span class="label">{{ l({ lo: 'ສະຖານະ Strategy', th: 'สถานะ Strategy', en: 'Strategy Status' }) }}</span>
                  <span class="value" :class="productStrategies[selectedProductForDetail.id]?.enabled ? 'text-success' : 'text-muted'">
                    {{ productStrategies[selectedProductForDetail.id]?.enabled ? l({ lo: 'ເປີດໃຊ້ສະເພາະສິນຄ້າ', th: 'เปิดใช้เฉพาะสินค้า', en: 'Custom Enabled' }) : l({ lo: 'ໃຊ້ຄ່າກາງບັນຊີ', th: 'ใช้ค่ากลางบัญชี', en: 'Account Default' }) }}
                  </span>
                </div>
                <div class="ssc-metric">
                  <span class="label">{{ l({ lo: 'Target CPA (ຈຸດຄຸ້ມທຶນ)', th: 'Target CPA (จุดคุ้มทุน)', en: 'Target CPA' }) }}</span>
                  <span class="value font-weight-bold">
                    {{ formatAmount(productStrategies[selectedProductForDetail.id]?.targetCost, selectedProductForDetail.currency) }}
                  </span>
                </div>
                <div class="ssc-metric">
                  <span class="label">{{ l({ lo: 'Scale Min Orders', th: 'Scale Min Orders', en: 'Scale Min Orders' }) }}</span>
                  <span class="value">
                    {{ productStrategies[selectedProductForDetail.id]?.scaleMinPurchases || 3 }} {{ l({ lo: 'ອໍເດີ', th: 'ออเดอร์', en: 'orders' }) }}
                  </span>
                </div>
                <div class="ssc-metric">
                  <span class="label">{{ l({ lo: 'Scale Max CPA', th: 'Scale Max CPA', en: 'Scale Max CPA' }) }}</span>
                  <span class="value">
                    {{ formatAmount(productStrategies[selectedProductForDetail.id]?.scaleMaxCPA, selectedProductForDetail.currency) }}
                  </span>
                </div>
              </div>
            </div>
          </div>

          <div v-if="selectedProductForDetail.description" class="detail-desc-box">
            <small class="text-muted">{{ l({ lo: 'ລາຍລະອຽດ:', th: 'รายละเอียด:', en: 'Description:' }) }}</small>
            <p>{{ selectedProductForDetail.description }}</p>
          </div>
        </v-card-text>
        <v-card-actions>
          <v-spacer/>
          <v-btn v-if="canCatalogWrite" variant="outlined" prepend-icon="mdi-link-variant" @click="openProductShare(selectedProductForDetail)">{{l({lo:'Link ສິນຄ້າ',th:'ลิงก์สินค้า',en:'Product link'})}}</v-btn>
          <v-btn color="primary" @click="detailDialog = false">{{ l({ lo: 'ປິດ', th: 'ปิด', en: 'Close' }) }}</v-btn>
        </v-card-actions>
      </v-card>
    </AppEditorDialog>

    <!-- Product Ad Strategy Dialog -->
    <v-dialog class="core-dialog" v-model="strategyDialog" max-width="680" scrollable>
      <v-card v-if="selectedProductForStrategy" class="dialog-card">
        <v-card-title class="dialog-title d-flex align-center justify-space-between">
          <div class="d-flex align-center">
            <v-icon icon="mdi-target-variant" color="deep-purple" class="mr-2" />
            <div>
              <div class="font-weight-bold text-subtitle-1">
                {{ l({ lo: 'ຍຸດທະສາດໂຄສະນາ & Auto-Pilot ແຍກຕາມສິນຄ້າ', th: 'ยุทธศาสตร์โฆษณา & Auto-Pilot แยกตามสินค้า', en: 'Per-Product Ad Strategy & Auto-Pilot' }) }}
              </div>
              <div class="text-caption text-muted font-weight-normal">
                {{ l({ lo: 'ຕັ້ງເກນ CPA, ເພດານງົບ ແລະ ເງື່ອນໄຂ Scale/Stop ໃຫ້ແທດເໝາະກັບກຳໄລຂອງສິນຄ້ານີ້', th: 'ตั้งเกณฑ์ CPA, เพดานงบ และเงื่อนไข Scale/Stop ให้ตรงกับกำไรของสินค้านี้', en: 'Tune CPA target, budget cap, and scale/stop rules tailored to this product’s margin.' }) }}
              </div>
            </div>
          </div>
          <v-btn icon="mdi-close" variant="text" size="small" aria-label="Close product strategy" @click="strategyDialog = false" />
        </v-card-title>

        <v-divider />

        <v-card-text style="max-height: 75vh; overflow-y: auto;" class="pa-4">
          <!-- Product Context Banner -->
          <div class="product-strategy-banner mb-4">
            <div
              class="banner-img"
              :style="selectedProductForStrategy.imageUrl ? `background-image: url(${selectedProductForStrategy.imageUrl}); background-size: cover; background-position: center;` : ''"
            >
              <v-icon v-if="!selectedProductForStrategy.imageUrl" icon="mdi-package-variant-closed" size="24" />
            </div>
            <div class="banner-info">
              <div class="d-flex align-center justify-space-between">
                <strong class="text-body-1">{{ selectedProductForStrategy.name }}</strong>
                <span v-if="selectedProductForStrategy.code" class="tag-pill tag-code">#{{ selectedProductForStrategy.code }}</span>
              </div>
              <div class="banner-numbers mt-1">
                <span>
                  <small>{{ l({ lo: 'ລາຄາຂາຍ:', th: 'ราคาขาย:', en: 'Price:' }) }}</small>
                  <strong>{{ selectedProductForStrategy.salePrice != null ? formatAmount(selectedProductForStrategy.salePrice, selectedProductForStrategy.currency) : selectedProductForStrategy.price }}</strong>
                </span>
                <span>
                  <small>{{ l({ lo: 'ຕົ້ນທຶນ:', th: 'ต้นทุน:', en: 'Cost:' }) }}</small>
                  <strong>{{ formatAmount(selectedProductForStrategy.cost, selectedProductForStrategy.currency) }}</strong>
                </span>
                <span>
                  <small>{{ l({ lo: 'ກຳໄລ/ໜ່ວຍ:', th: 'กำไร/หน่วย:', en: 'Profit/unit:' }) }}</small>
                  <strong class="text-success">{{ formatAmount(unitProfit(selectedProductForStrategy), selectedProductForStrategy.currency) }}</strong>
                </span>
              </div>
            </div>
          </div>

          <!-- Linked Auto-Reply Flows & Ads Banner -->
          <div class="flow-sync-banner mb-4">
            <div class="d-flex align-center justify-space-between">
              <div class="d-flex align-center">
                <v-icon icon="mdi-robot-outline" color="indigo" class="mr-2" size="20" />
                <div>
                  <div class="text-caption font-weight-bold">
                    {{ l({ lo: 'ການຜູກກັບ Auto-Reply & Meta Ads', th: 'การผูกกับ Auto-Reply & Meta Ads', en: 'Linked Auto-Reply & Meta Ads' }) }}
                  </div>
                  <div class="text-caption text-muted">
                    <template v-if="productAutomations(selectedProductForStrategy.id).length">
                      {{ l({ lo: 'ສິນຄ້ານີ້ຜູກກັບ', th: 'สินค้านี้ผูกกับ', en: 'Linked to' }) }}
                      <strong>{{ productAutomations(selectedProductForStrategy.id).length }} Flow</strong>
                      ({{ getProductAdCount(selectedProductForStrategy.id) }} {{ l({ lo: 'ແອດໂຄສະນາ', th: 'แอดโฆษณา', en: 'linked ads' }) }})
                    </template>
                    <template v-else>
                      {{ l({ lo: 'ຍັງບໍ່ມີ Auto-Reply flow ຜູກກັບສິນຄ້ານີ້. ສາມາດຜູກໄດ້ທີ່ເມນູ Auto Replies.', th: 'ยังไม่มี Auto-Reply flow ผูกกับสินค้านี้ ผูกได้ที่เมนู Auto Replies', en: 'No auto-reply flow linked yet. Connect in Auto Replies.' }) }}
                    </template>
                  </div>
                </div>
              </div>
              <v-btn
                v-if="getProductAdCount(selectedProductForStrategy.id) > 0"
                variant="tonal"
                color="primary"
                size="small"
                prepend-icon="mdi-bullhorn-outline"
                @click="goToProductAds(selectedProductForStrategy.id)"
              >
                {{ l({ lo: 'ເບິ່ງແອດຂອງສິນຄ້ານີ້', th: 'ดูแอดของสินค้านี้', en: 'View Product Ads' }) }}
              </v-btn>
              <v-btn
                v-else
                variant="text"
                color="indigo"
                size="small"
                prepend-icon="mdi-plus"
                to="/auto-replies"
              >
                {{ l({ lo: 'ຜູກ Auto-Reply', th: 'ผูก Auto-Reply', en: 'Link Auto-Reply' }) }}
              </v-btn>
            </div>
          </div>

          <v-alert type="info" variant="tonal" class="mb-3">{{l({lo:'Margin ຄິດຈາກລາຄາແລະຕົ້ນທຶນທີ່ບັນທຶກ. CPA, ຄ່າ Ads, VAT, ຄ່າສົ່ງ/ຕີກັບ ແລະງົບຕ້ອງກວດໃນ Finance ກ່ອນ.',th:'Margin คำนวณจากราคาและต้นทุนที่บันทึก CPA, VAT, ค่าส่ง/ตีกลับ และงบต้องตรวจใน Finance ก่อน',en:'Catalog margin uses recorded price and cost. Review actual CPA, VAT, shipping/returns and budget in Finance first.'})}}</v-alert>
          <!-- Strategy Enable & Auto-Calculate Bar -->
          <div class="d-flex align-center justify-space-between mb-4 pa-3 bg-surface-variant rounded-lg">
            <div>
              <v-switch
                v-model="strategyForm.enabled"
                color="deep-purple"
                hide-details
                density="compact"
                :label="l({ lo: 'ເປີດໃຊ້ຍຸດທະສາດສະເພາະສິນຄ້ານີ້ (Enable Custom Strategy)', th: 'เปิดใช้ยุทธศาสตร์เฉพาะสินค้านี้', en: 'Enable Custom Strategy for this Product' })"
              />
              <div class="text-caption text-muted ml-8">
                {{ strategyForm.enabled ? l({ lo: 'ເກນໃນສະກຸນເງິນສິນຄ້າ · ຕັ້ງແຍກຕາມບັນຊີ Ads ກ່ອນນຳໃຊ້', th: 'ระบบจะใช้เกณฑ์เหล่านี้แทนค่ากลางบัญชี เมื่อประเมินแอดของสินค้านี้', en: 'Rules will override account defaults when evaluating ads for this product.' }) : l({ lo: 'ປິດຢູ່ (ແອດຂອງສິນຄ້ານີ້ຈະໃຊ້ຄ່າກາງບັນຊີ Ads)', th: 'ปิดอยู่ (แอดของสินค้านี้จะใช้ค่ากลางบัญชี Ads)', en: 'Disabled (Will fallback to account default settings).' }) }}
              </div>
            </div>
            <v-btn
              variant="flat"
              color="deep-purple"
              size="small"
              prepend-icon="mdi-calculator-variant"
              @click="autoCalcCurrentStrategy"
            >
              {{ l({ lo: 'ຄິດໄລ່ອັດຕະໂນມັດ', th: 'คำนวณอัตโนมัติ', en: 'Auto-Calculate' }) }}
            </v-btn>
          </div>

          <!-- Form Fields Grid -->
          <div class="strategy-form-grid" :class="{ 'opacity-50 pointer-events-none': !strategyForm.enabled }">
            <!-- 1. Target CPA -->
            <div class="form-group-item">
              <label class="form-label">
                <v-icon icon="mdi-bullseye-arrow" size="14" class="mr-1 text-primary" />
                {{ l({ lo: 'Target CPA (ຕົ້ນທຶນຕໍ່ອໍເດີທີ່ຕ້ອງການ)', th: 'Target CPA (ต้นทุนต่อออเดอร์ที่ต้องการ)', en: 'Target CPA (Cost/Purchase)' }) }}
              </label>
              <NumericField
                v-model.number="strategyForm.targetCost"
                variant="outlined"
                density="compact"
                hide-details
                :suffix="selectedProductForStrategy.currency || 'LAK'"
                placeholder="—"
              />
              <span class="field-hint">
                {{ l({ lo: 'ເພດານຕົ້ນທຶນໂຄສະນາຕໍ່ 1 ອໍເດີ ທີ່ຖືວ່າຄຸ້ມຄ່າກຳໄລ', th: 'เพดานต้นทุนโฆษณาต่อ 1 ออเดอร์ที่ถือว่าคุ้มค่ากำไร', en: 'Target acquisition cost per purchase for healthy profit' }) }}
              </span>
            </div>

            <!-- 2. Gross Margin % -->
            <div class="form-group-item">
              <label class="form-label">
                <v-icon icon="mdi-percent" size="14" class="mr-1 text-teal" />
                {{ l({ lo: 'Gross Profit Margin % (ອັດຕາກຳໄລຂັ້ນຕົ້ນ)', th: 'Gross Profit Margin % (อัตรากำไรขั้นต้น)', en: 'Gross Profit Margin %' }) }}
              </label>
              <NumericField
                v-model.number="strategyForm.grossMargin"
                variant="outlined"
                density="compact"
                hide-details
                suffix="%"
                placeholder="—"
              />
              <span class="field-hint">
                {{ l({ lo: 'Margin ຈາກທະບຽນສິນຄ້າ, ບໍ່ແມ່ນກຳໄລສຸດທິ', th: 'Margin จากทะเบียนสินค้า ไม่ใช่กำไรสุทธิ', en: 'Catalog margin only; not net profit' }) }}
              </span>
            </div>

            <!-- 3. Scale Min Purchases -->
            <div class="form-group-item">
              <label class="form-label">
                <v-icon icon="mdi-cart-check" size="14" class="mr-1 text-success" />
                {{ l({ lo: 'Scale Min Purchases (ອໍເດີຂັ້ນຕ່ຳເພື່ອ Scale)', th: 'Scale Min Purchases (ออเดอร์ขั้นต่ำเพื่อ Scale)', en: 'Scale Min Purchases' }) }}
              </label>
              <NumericField
                v-model.number="strategyForm.scaleMinPurchases"
                variant="outlined"
                density="compact"
                hide-details
                :suffix="l({ lo: 'ອໍເດີ', th: 'ออเดอร์', en: 'orders' })"
                placeholder="3"
              />
              <span class="field-hint">
                {{ l({ lo: 'ແອດຕ້ອງມີອໍເດີຂັ້ນຕ່ຳເທົ່ານີ້ຈຶ່ງອະນຸຍາດໃຫ້ເພີ່ມງົບ (Scale)', th: 'แอดต้องมีออเดอร์ขั้นต่ำเท่านี้จึงอนุญาตให้เพิ่มงบ (Scale)', en: 'Minimum verified purchases before Auto-Pilot scales budget' }) }}
              </span>
            </div>

            <!-- 4. Scale Max CPA -->
            <div class="form-group-item">
              <label class="form-label">
                <v-icon icon="mdi-currency-usd" size="14" class="mr-1 text-warning" />
                {{ l({ lo: 'Scale Max CPA (CPA ສູງສຸດທີ່ອະນຸຍາດ Scale)', th: 'Scale Max CPA (CPA สูงสุดที่อนุญาต Scale)', en: 'Scale Max CPA' }) }}
              </label>
              <NumericField
                v-model.number="strategyForm.scaleMaxCPA"
                variant="outlined"
                density="compact"
                hide-details
                :suffix="selectedProductForStrategy.currency || 'LAK'"
                placeholder="—"
              />
              <span class="field-hint">
                {{ l({ lo: 'ຖ້າ CPA ສູງເກີນຄ່ານີ້ ລະບົບຈະບໍ່ເພີ່ມງົບໃຫ້ ເພື່ອປ້ອງກັນຂາດທຶນ', th: 'ถ้า CPA สูงเกินค่านี้ ระบบจะไม่เพิ่มงบให้ เพื่อป้องกันขาดทุน', en: 'Do not scale if CPA exceeds this threshold' }) }}
              </span>
            </div>

            <!-- 5. Max Daily Budget Cap -->
            <div class="form-group-item">
              <label class="form-label">
                <v-icon icon="mdi-shield-lock-outline" size="14" class="mr-1 text-info" />
                {{ l({ lo: 'Max Daily Budget Cap (ເພດານງົບສູງສຸດຕໍ່ມື້)', th: 'Max Daily Budget Cap (เพดานงบสูงสุดต่อวัน)', en: 'Max Daily Budget Cap' }) }}
              </label>
              <NumericField
                v-model.number="strategyForm.scaleMaxDailyBudgetCap"
                variant="outlined"
                density="compact"
                hide-details
                :suffix="selectedProductForStrategy.currency || 'LAK'"
                placeholder="ບໍ່ຈຳກັດ"
              />
              <span class="field-hint">
                {{ l({ lo: 'ເພດານງົບສູງສຸດຕໍ່ມື້ ປ້ອງກັນບໍ່ໃຫ້ແອດ Scale ງົບເກີນກຳນົດ', th: 'เพดานงบสูงสุดต่อวัน ป้องกันไม่ให้แอด Scale งบเกินกำหนด', en: 'Hard cap on daily budget during automatic scaling' }) }}
              </span>
            </div>

            <!-- 6. Stop-Loss Spend -->
            <div class="form-group-item">
              <label class="form-label">
                <v-icon icon="mdi-hand-back-left" size="14" class="mr-1 text-error" />
                {{ l({ lo: 'Stop-Loss Spend (ງົບຮອດນີ້ແລ້ວບໍ່ມີອໍເດີໃຫ້ຢຸດ)', th: 'Stop-Loss Spend (งบถึงนี้แล้วไม่มีออเดอร์ให้หยุด)', en: 'Stop-Loss Spend (Pause threshold)' }) }}
              </label>
              <NumericField
                v-model.number="strategyForm.stopMinSpend"
                variant="outlined"
                density="compact"
                hide-details
                :suffix="selectedProductForStrategy.currency || 'LAK'"
                placeholder="—"
              />
              <span class="field-hint">
                {{ l({ lo: 'ຖ້າແອດໃຊ້ງົບຮອດນີ້ແລ້ວຍັງບໍ່ມີອໍເດີ (0 purchases) ຈະແນະນຳໃຫ້ຢຸດ (Pause)', th: 'ถ้าแอดใช้งบถึงนี้แล้วยังไม่มีออเดอร์ (0 purchases) จะแนะนำให้หยุด (Pause)', en: 'Recommend pause if spent this amount with zero purchases' }) }}
              </span>
            </div>
          </div>
        </v-card-text>

        <v-divider />

        <v-card-actions class="pa-3">
          <v-btn
            v-if="selectedProductForStrategy"
            variant="text"
            color="error"
            size="small"
            prepend-icon="mdi-restore"
            @click="resetAdStrategy"
          >
            {{ l({ lo: 'ລ້າງຄ່າ (ໃຊ້ຄ່າກາງ)', th: 'ล้างค่า (ใช้ค่ากลาง)', en: 'Reset to Default' }) }}
          </v-btn>
          <v-spacer />
          <v-btn variant="text" @click="strategyDialog = false">
            {{ l({ lo: 'ຍົກເລີກ', th: 'ยกเลิก', en: 'Cancel' }) }}
          </v-btn>
          <v-btn
            color="deep-purple"
            variant="flat"
            :loading="strategySaving"
            prepend-icon="mdi-content-save"
            @click="saveAdStrategy"
          >
            {{ l({ lo: ' ບັນທຶກຍຸດທະສາດ', th: ' บันทึกยุทธศาสตร์', en: ' Save Strategy' }) }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- Delete Confirmation Dialog -->
    <v-dialog class="core-dialog" v-model="deleteDialog" max-width="500">
      <v-card class="dialog-card">
        <v-card-title>{{ l({ lo: 'ລຶບສິນຄ້າ?', th: 'ลบสินค้า?', en: 'Delete product?' }) }}</v-card-title>
        <v-card-text>
          <v-alert v-if="notice && noticeType === 'error'" type="error" variant="tonal" class="mb-3">{{ notice }}</v-alert>
          <template v-if="productToDelete && productAutomations(productToDelete.id).length">
            <v-alert type="warning" variant="tonal" class="mb-3">
              {{ l({ lo: 'ຍັງລຶບບໍ່ໄດ້ ເພາະສິນຄ້ານີ້ຖືກໃຊ້ໃນ Automation', th: 'ยังลบไม่ได้ เพราะสินค้านี้ถูกใช้ใน Automation', en: 'This product cannot be deleted while an Automation uses it.' }) }}
            </v-alert>
            <div class="dependency-list">
              <NuxtLink v-for="flow in productAutomations(productToDelete.id)" :key="flow.id" to="/auto-replies">
                <v-icon icon="mdi-robot-outline"/>
                <span>
                  <strong>{{ flow.name }}</strong>
                  <small>{{ flow.targets.length }} {{ l({ lo: 'ເປົ້າໝາຍ', th: 'เป้าหมาย', en: 'targets' }) }}</small>
                </span>
                <v-icon icon="mdi-arrow-right"/>
              </NuxtLink>
            </div>
          </template>
          <p v-else>
            {{ l({ lo: `ຢືນຢັນການລຶບ “${productToDelete?.name || ''}”. ການກະທຳນີ້ຍ້ອນກັບບໍ່ໄດ້.`, th: `ยืนยันการลบ “${productToDelete?.name || ''}” การดำเนินการนี้ย้อนกลับไม่ได้`, en: `Delete “${productToDelete?.name || ''}”? This action cannot be undone.` }) }}
          </p>
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" @click="deleteDialog = false">{{ l({ lo: 'ຍົກເລີກ', th: 'ยกเลิก', en: 'Cancel' }) }}</v-btn>
          <v-spacer/>
          <v-btn
            v-if="productToDelete && !productAutomations(productToDelete.id).length"
            color="error"
            :loading="deleting"
            @click="deleteProduct"
          >
            {{ l({ lo: 'ລຶບສິນຄ້າ', th: 'ลบสินค้า', en: 'Delete product' }) }}
          </v-btn>
          <v-btn v-else color="primary" to="/auto-replies">
            {{ l({ lo: 'ໄປຈັດການ Automation', th: 'ไปจัดการ Automation', en: 'Manage Automations' }) }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <!-- Fullscreen Product Image Dialog -->
    <v-dialog class="core-dialog" v-model="fullImageModalOpen" max-width="640">
      <v-card class="pa-2 bg-grey-darken-4 text-center">
        <div class="d-flex justify-space-between align-center px-2 py-1">
          <span class="text-subtitle-2 font-weight-bold text-white">{{ l({ lo: 'ຮູບພາບສິນຄ້າ', th: 'รูปภาพสินค้า', en: 'Product Image' }) }}</span>
          <v-btn icon="mdi-close" aria-label="Close image" variant="text" size="small" color="white" @click="fullImageModalOpen = false" />
        </div>
        <img :src="fullImageModalUrl" alt="Product Image" style="max-height: 80vh; max-width: 100%; object-fit: contain; border-radius: 8px;" />
      </v-card>
    </v-dialog>
  </div>
</template>

<style scoped>
.stock-setup-banner{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap;padding:12px 14px;margin-bottom:12px;border:1px solid var(--color-border-subtle);border-radius:10px;background:var(--color-surface);font-size:14px}.stock-setup-banner div{display:grid;gap:3px;min-width:0}.stock-setup-banner small{font-size:12px;color:var(--color-text-secondary)}.stock-setup-banner a{color:var(--color-primary);min-height:44px;display:flex;align-items:center;font-weight:650;text-decoration:none}
.sku-stock-grid{margin:10px 0}.sku-stock-row{display:grid;grid-template-columns:minmax(0,1fr) 72px 100px;gap:8px;align-items:center;border-bottom:1px solid var(--color-border-subtle);padding:8px 0;font-size:13px}.sku-stock-row small{display:block;color:var(--color-text-muted)}.sku-stock-row input{min-width:0;min-height:44px;border:1px solid var(--color-border);border-radius:8px;text-align:center;font-size:16px;padding:6px;background:var(--color-surface);color:var(--color-text)}.stock-reasons{display:flex;gap:6px;margin:8px 0 14px;flex-wrap:wrap}.stock-reasons :deep(.v-btn){flex:1;min-height:44px;text-transform:none}.stock-location-item small{display:block}
.products-page {
  padding-bottom: 40px;
}
.product-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}
.product-search-box {
  position: relative;
  display: flex;
  align-items: center;
  max-width: 420px;
  width: 100%;
}
.product-search-box input {
  width: 100%;
  height: 40px;
  border: 1px solid var(--color-border);
  border-radius: 20px;
  padding: 0 32px 0 36px;
  font-size: 13px;
  background: var(--color-surface);
  color: var(--color-text);
  outline: none;
  transition: border-color .15s ease;
}
.product-search-box input:focus {
  border-color: var(--color-primary);
}
.product-search-box .search-icon {
  position: absolute;
  left: 12px;
  color: var(--color-text-muted);
  pointer-events: none;
}
.product-search-box .clear-btn {
  position: absolute;
  right: 10px;
  background: none;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
}
.product-count-chip {
  padding: 6px 14px;
  border-radius: 20px;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  font-size: 12px;
  font-weight: 750;
  color: var(--color-text-secondary);
}
.product-title-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.product-title-link {
  cursor: pointer;
}
.product-title-link:hover {
  color: var(--color-primary);
}
.price-tag {
  display: inline-block;
  padding: 2px 8px;
  border-radius: 10px;
  background: var(--color-success-soft);
  color: var(--color-success);
  border: 1px solid var(--color-success-border);
  font-size: 12.5px;
  font-weight: 800;
}
.product-tags-row {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  margin: 4px 0 6px;
}
.tag-pill {
  font-size: 12px;
  font-weight: 700;
  padding: 4px 8px;
  line-height: 1.4;
  border-radius: 8px;
}
.tag-category {
  background: var(--color-primary-soft);
  color: var(--color-primary);
  border: 1px solid var(--color-primary-soft);
}
.tag-barcode {
  background: var(--color-background);
  color: var(--color-text-muted);
  border: 1px solid var(--color-border);
  display: inline-flex;
  align-items: center;
}
.tag-unit {
  background: #fdf4ff;
  color: #a855f7;
  border: 1px solid var(--color-purple-soft);
}
.tag-autoreply {
  background: var(--color-primary-soft);
  color: var(--color-primary);
  border: 1px solid var(--color-info-border);
  display: inline-flex;
  align-items: center;
  transition: all .15s ease;
}
.tag-autoreply:hover {
  background: var(--color-primary-softer);
}
.tag-strategy {
  background: var(--color-purple-soft);
  color: #6b21a8;
  border: 1px solid #e9d5ff;
  display: inline-flex;
  align-items: center;
  transition: all .15s ease;
}
.tag-strategy:hover {
  background: var(--color-purple-soft);
}
.ad-count-sub {
  font-size: 12px;
  opacity: 0.8;
  margin-left: 2px;
}
.code-copy-pill {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 3px 9px;
  border-radius: 12px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
  border: 1px solid color-mix(in srgb, var(--color-primary) 30%, transparent);
  font-size: 12px;
  cursor: pointer;
  transition: all .15s ease;
}
.code-copy-pill:hover {
  background: var(--color-primary);
  color: var(--color-surface);
}
.inventory-row {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 7px;
  margin-top: 10px;
}
.inventory-row > span {
  display: grid;
  padding: 8px;
  border-radius: 9px;
  background: var(--color-background);
}
.inventory-row small {
  font-size: 12px;
}
.inventory-row strong {
  font-size: 12px;
  overflow-wrap: anywhere;
}
.money-grid {
  display: grid;
  grid-template-columns: 2fr 1fr;
  gap: 10px;
}
.fields-2col {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}
.fields-3col {
  display: grid;
  grid-template-columns: 1fr 1fr 1fr;
  gap: 10px;
}
.image-upload-wrapper {
  display: flex;
  gap: 16px;
  align-items: center;
}
.image-preview {
  width: 80px;
  height: 80px;
  border-radius: 12px;
  background-color: var(--color-surface-variant);
  background-size: cover;
  background-position: center;
  display: grid;
  place-items: center;
  position: relative;
  border: 1px solid var(--color-border);
}
.upload-loader {
  position: absolute;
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
  letter-spacing: .04em;
}
.page-head h2 {
  margin: 0 0 7px;
  font-size: 24px;
}
.page-head span {
  color: var(--color-text-secondary);
  font-size: 13px;
}
.head-actions {
  display: flex;
  gap: 10px;
  flex-wrap: wrap;
  justify-content: flex-end;
}
.product-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}
.product-card {
  display: grid;
  grid-template-columns: auto 1fr auto;
  gap: 15px;
  align-items: start;
  padding: 20px;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
}
.product-icon {
  width: 56px;
  height: 56px;
  display: grid;
  place-items: center;
  color: var(--color-primary);
  background: var(--color-primary-soft);
  border-radius: 14px;
  flex-shrink: 0;
  cursor: pointer;
}
.product-actions {
  display: flex;
  gap: 2px;
}
.product-card h3 {
  margin: 0;
  font-size: 15px;
  font-weight: 750;
}
.product-desc {
  min-height: 28px;
  margin: 4px 0 6px;
  color: var(--color-text-secondary);
  font-size: 12px;
  line-height: 1.4;
}
.product-card small {
  color: var(--color-text-muted);
  font-size: 12px;
}

.product-mini-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px;
  background: var(--color-surface-variant);
  border-radius: 8px;
}
.warehouse-stocks-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.stock-location-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px;
  background: var(--color-background);
  border: 1px solid var(--color-border);
  border-radius: 8px;
}
.location-info {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
}
.badge-mini-def {
  font-size: 12px;
  background: var(--color-warning-soft);
  color: var(--color-warning);
  padding: 1px 6px;
  border-radius: 6px;
  font-weight: 700;
}
.location-qty {
  display: flex;
  align-items: center;
  gap: 4px;
}
.stock-number {
  font-size: 15px;
  font-weight: 800;
  color: var(--color-primary);
}
.adjust-box {
  padding: 14px;
  background: var(--color-surface-variant);
  border-radius: 10px;
}

.detail-top-card {
  display: flex;
  align-items: center;
  gap: 16px;
  margin-bottom: 16px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--color-border);
}
.detail-img {
  width: 72px;
  height: 72px;
  border-radius: 12px;
  background-color: var(--color-surface-variant);
  background-size: cover;
  background-position: center;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 1px solid var(--color-border);
}
.detail-headings h3 {
  margin: 0 0 6px;
  font-size: 18px;
  font-weight: 800;
}
.detail-price-badge {
  display: inline-block;
  padding: 3px 10px;
  background: var(--color-success-soft);
  color: var(--color-success);
  border: 1px solid var(--color-success-border);
  border-radius: 10px;
  font-size: 13px;
  font-weight: 800;
}
.detail-specs-grid {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 8px;
}
.spec-cell {
  display: flex;
  flex-direction: column;
  padding: 8px 10px;
  background: var(--color-background);
  border: 1px solid var(--color-border);
  border-radius: 8px;
}
.spec-cell small {
  font-size: 12px;
  color: var(--color-text-muted);
}
.spec-cell strong {
  font-size: 12.5px;
  color: var(--color-text);
}
.detail-stocks-section h4 {
  font-size: 13px;
  font-weight: 750;
}
.stocks-table-mini {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.stock-mini-row {
  display: flex;
  justify-content: space-between;
  padding: 6px 10px;
  background: var(--color-surface-variant);
  border-radius: 6px;
  font-size: 12.5px;
}
.detail-desc-box {
  padding: 10px;
  background: var(--color-surface-variant);
  border-radius: 8px;
  font-size: 12.5px;
}
.detail-desc-box p {
  margin: 4px 0 0;
}

.dependency-list {
  display: grid;
  gap: 8px;
}
.dependency-list a {
  display: grid;
  grid-template-columns: auto 1fr auto;
  align-items: center;
  gap: 10px;
  padding: 11px;
  color: var(--color-text);
  background: var(--color-background);
  border: 1px solid var(--color-border);
  border-radius: 10px;
  text-decoration: none;
}
.dependency-list a span {
  display: grid;
}
.dependency-list small {
  color: var(--color-text-secondary);
}
.empty-state {
  min-height: 390px;
  display: grid;
  place-items: center;
  align-content: center;
  text-align: center;
  padding: 36px;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: var(--radius-lg);
}
.empty-state > div {
  width: 58px;
  height: 58px;
  display: grid;
  place-items: center;
  color: var(--color-primary);
  background: var(--color-primary-soft);
  border-radius: 17px;
}
.empty-state h2 {
  margin: 18px 0 6px;
}
.empty-state p {
  max-width: 480px;
  margin: 0 0 20px;
  color: var(--color-text-secondary);
}
.dialog-card {
  border-radius: var(--radius-lg) !important;
}
.form {
  display: grid;
  gap: 4px;
  padding-top: 18px !important;
}
.inline-action {
  border: 0;
  color: var(--color-primary);
  background: none;
  font-weight: 800;
  cursor: pointer;
}
.text-red {
  color: var(--color-error) !important;
}

@media (max-width: 760px) {
  .product-grid {
    grid-template-columns: 1fr;
  }
  .detail-specs-grid {
    grid-template-columns: repeat(2, 1fr);
  }
}
@media (max-width: 640px) {
  .page-head {
    display: grid;
    padding: 16px;
    border-radius: 18px;
  }
  .head-actions {
    display: grid;
    grid-template-columns: 1fr 1fr;
    width: 100%;
    gap: 8px;
  }
  .product-card {
    padding: 14px 16px;
    border-radius: 16px;
    gap: 12px;
  }
  .product-icon {
    width: 48px;
    height: 48px;
    border-radius: 12px;
  }
  .image-upload-wrapper {
    flex-direction: column;
    align-items: flex-start;
  }
  .money-grid, .fields-2col {
    grid-template-columns: 1fr;
  }
}

/* Variant Builder & Table Styles */
.tag-color {
  background: var(--color-error-soft);
  color: var(--color-error);
  border: 1px solid var(--color-error-soft);
  display: inline-flex;
  align-items: center;
}
.tag-size {
  background: var(--color-success-soft);
  color: var(--color-success);
  border: 1px solid var(--color-success-soft);
  display: inline-flex;
  align-items: center;
}
.tag-variants {
  background: var(--color-purple-soft);
  color: #7e22ce;
  border: 1px solid var(--color-purple-soft);
  display: inline-flex;
  align-items: center;
}
.variant-builder-box {
  background: var(--color-background);
  border: 1px dashed var(--color-border);
  border-radius: 12px;
  padding: 12px 14px;
}
.variant-actions-bar {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}
.variant-matrix-table {
  border: 1px solid var(--color-border);
  border-radius: 8px;
  overflow-x: auto;
  -webkit-overflow-scrolling: touch;
  background: var(--color-surface);
  margin-top: 8px;
}
.variant-table-header {
  display: grid;
  grid-template-columns: 1.2fr 1.2fr 1fr 1.2fr 104px;
  gap: 6px;
  padding: 8px 10px;
  background: var(--color-background);
  font-size: 12px;
  font-weight: 700;
  color: var(--color-text-secondary);
  border-bottom: 1px solid var(--color-border);
  min-width: 420px;
}
.variant-table-row {
  display: grid;
  grid-template-columns: 1.2fr 1.2fr 1fr 1.2fr 104px;
  gap: 6px;
  align-items: center;
  padding: 6px 10px;
  border-bottom: 1px solid var(--color-border);
  min-width: 420px;
}
.variant-table-row:last-child {
  border-bottom: none;
}
.variant-input {
  width: 100%;
  padding: 5px 8px;
  font-size: 12px;
  border: 1px solid var(--color-border);
  border-radius: 6px;
  background: var(--color-background);
  color: var(--color-text);
  outline: none;
}
.variant-input:focus {
  border-color: var(--color-primary);
}
.qty-box {
  font-weight: 700;
  color: var(--color-primary);
}
.btn-del-variant {
  border: none;
  background: none;
  color: var(--color-error);
  cursor: pointer;
  padding: 4px;
  display: grid;
  place-items: center;
  border-radius: 4px;
}
.btn-del-variant:hover {
  background: var(--color-error-soft);
}
.variant-table-footer {
  padding: 8px 10px;
  background: var(--color-background);
  border-top: 1px dashed var(--color-border);
  text-align: right;
}

/* Detail Modal Variants Table */
.detail-variants-section {
  background: var(--color-background);
  border: 1px solid var(--color-border);
  border-radius: 12px;
  padding: 12px;
}
.detail-variants-table {
  border: 1px solid var(--color-border);
  border-radius: 8px;
  overflow: hidden;
  background: var(--color-surface);
}
.dvt-header {
  display: grid;
  grid-template-columns: 1.2fr 1.2fr 1.2fr 1fr;
  padding: 8px 12px;
  background: var(--color-background);
  font-size: 12px;
  font-weight: 700;
  color: var(--color-text-secondary);
  border-bottom: 1px solid var(--color-border);
}
.dvt-row {
  display: grid;
  grid-template-columns: 1.2fr 1.2fr 1.2fr 1fr;
  align-items: center;
  padding: 8px 12px;
  border-bottom: 1px solid var(--color-border);
  font-size: 12px;
}
.dvt-row:last-child {
  border-bottom: none;
}
.dvt-color {
  display: flex;
  align-items: center;
  gap: 6px;
  font-weight: 600;
}
.dot-swatch {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--color-primary);
}
.size-pill {
  display: inline-block;
  padding: 2px 7px;
  background: var(--color-success-soft);
  color: var(--color-success);
  border-radius: 6px;
  font-size: 12px;
}
.qty-badge {
  display: inline-block;
  padding: 2px 8px;
  background: var(--color-primary-soft);
  color: var(--color-primary);
  border-radius: 12px;
  font-weight: 700;
  font-size: 12px;
}
.qty-badge.zero-stock {
  background: var(--color-error-soft);
  color: var(--color-error);
}

/* Product Ad Strategy styles */
.detail-strategy-section h4 {
  font-size: 13px;
  font-weight: 750;
}
.strategy-summary-card {
  padding: 10px 12px;
  background: var(--color-surface-variant);
  border: 1px solid var(--color-border);
  border-radius: 8px;
}
.ssc-flow-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}
.ssc-metrics-grid {
  display: grid;
  grid-template-columns: repeat(4, 1fr);
  gap: 8px;
}
@media (max-width: 600px) {
  .ssc-metrics-grid {
    grid-template-columns: repeat(2, 1fr);
  }
}
.ssc-metric {
  display: flex;
  flex-direction: column;
  padding: 6px 8px;
  background: var(--color-surface);
  border: 1px solid var(--color-border);
  border-radius: 6px;
}
.ssc-metric .label {
  font-size: 12px;
  color: var(--color-text-muted);
}
.ssc-metric .value {
  font-size: 12px;
  color: var(--color-text);
}

.product-strategy-banner {
  display: flex;
  gap: 12px;
  padding: 12px;
  background: var(--color-surface-variant);
  border: 1px solid var(--color-border);
  border-radius: 10px;
}
.product-strategy-banner .banner-img {
  width: 64px;
  height: 64px;
  border-radius: 8px;
  background-color: var(--color-background);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}
.product-strategy-banner .banner-info {
  flex: 1;
  min-width: 0;
}
.banner-numbers {
  display: flex;
  gap: 16px;
  flex-wrap: wrap;
}
.banner-numbers > span {
  display: flex;
  flex-direction: column;
  font-size: 12px;
}
.banner-numbers small {
  color: var(--color-text-muted);
  font-size: 12px;
}
.flow-sync-banner {
  padding: 10px 12px;
  background: rgba(99, 102, 241, 0.08);
  border: 1px solid rgba(99, 102, 241, 0.25);
  border-radius: 8px;
}
.strategy-form-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 14px;
}
@media (max-width: 600px) {
  .strategy-form-grid {
    grid-template-columns: 1fr;
  }
}
.form-group-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.form-label {
  font-size: 12px;
  font-weight: 700;
  display: flex;
  align-items: center;
  color: var(--color-text);
}
.field-hint {
  font-size: 12px;
  color: var(--color-text-muted);
  line-height: 1.3;
}
.tag-code {
  background: var(--color-primary-soft);
  color: var(--color-primary);
  border: 1px solid color-mix(in srgb, var(--color-primary) 30%, transparent);
}

/* Mobile-first catalog: compact rows, full-width search, thumb-friendly actions. */
.products-page{width:min(100%,1040px);margin:0 auto}
.app-page-head{display:flex;align-items:flex-end;justify-content:space-between;gap:20px;margin-bottom:16px;padding:4px 2px 18px;border-bottom:1px solid var(--color-border)}
.head-content{max-width:680px}.head-content h1{margin:0 0 6px;font-size:clamp(24px,5vw,31px);line-height:1.2;letter-spacing:-.025em}.head-content p{margin:0;color:var(--color-text-secondary);font-size:14px;line-height:1.6}
.head-actions{display:flex;gap:8px;flex-wrap:wrap;justify-content:flex-end}.head-actions :deep(.v-btn){min-height:44px}
.product-toolbar{position:sticky;top:0;z-index:8;display:flex;align-items:center;gap:10px;padding:10px 0;background:var(--color-background)}
.product-search-box{min-height:46px;flex:1}.product-grid{display:grid;grid-template-columns:1fr;gap:10px}
.product-card{display:grid;grid-template-columns:84px minmax(0,1fr) auto;align-items:start;gap:14px;padding:14px;border:1px solid var(--color-border);border-radius:15px;background:var(--color-surface);box-shadow:none}
.product-icon{width:84px;height:84px;border-radius:12px}.product-title-row{align-items:flex-start}.product-title-link{font-size:15px;line-height:1.45}.price-tag{font-size:14px;white-space:nowrap}
.product-desc{display:-webkit-box;overflow:hidden;-webkit-box-orient:vertical;-webkit-line-clamp:2}.inventory-row{margin-top:11px;padding-top:10px;border-top:1px solid var(--color-border-subtle)}
.product-actions{display:grid;grid-template-columns:repeat(2,44px);gap:2px}.product-actions :deep(.v-btn){width:44px;height:44px}
@media(max-width:640px){.products-page{width:100%}.app-page-head{display:grid;gap:14px;padding:0 0 14px}.head-actions{display:grid;grid-template-columns:1fr 1fr}.head-actions :deep(.v-btn){width:100%}.product-toolbar{margin:0 -14px!important;padding:9px 14px}.product-count-chip{display:none}.product-card{grid-template-columns:70px minmax(0,1fr);gap:11px;margin:0 -14px;padding:14px;border-right:0;border-left:0;border-radius:0}.product-icon{width:70px;height:70px}.product-actions{grid-column:1/-1;display:flex;justify-content:flex-end;border-top:1px solid var(--color-border-subtle);padding-top:7px}.product-tags-row{gap:4px}.inventory-row{grid-template-columns:repeat(3,1fr);gap:5px}.inventory-row span{min-width:0}.inventory-row strong{font-size:12px}.product-title-row{display:grid;gap:4px}.price-tag{width:max-content}.empty-state{margin:0 -14px;border-right:0;border-left:0;border-radius:0}}
@media(max-width:640px){
  .variant-table-header{display:none}
  .variant-table-row{min-width:0;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;padding:12px}
  .variant-input{min-width:0;min-height:44px;font-size:14px}
  .btn-del-variant{min-height:44px;min-width:44px;grid-column:2;justify-self:end}
  .variant-matrix-table{overflow:visible}
}
.catalog-result{margin:0 0 10px;color:var(--color-text-secondary);font-size:13px}
/* Place required selling fields first and optional tasks in their own sections. */
.editor-section-title{font-size:16px;font-weight:700;margin:0 0 12px;color:var(--color-text)}
.editor-section{margin:12px 0;border:1px solid var(--color-border);border-radius:12px;background:var(--color-surface);padding:0 12px}
.editor-section>summary{font-weight:650;min-height:48px;padding:14px 0;cursor:pointer;color:var(--color-text);overflow-wrap:anywhere}
.editor-section[open]>summary{margin-bottom:12px;border-bottom:1px solid var(--color-border)}
.editor-section>summary span{color:var(--color-text-secondary);font-size:12px}
.product-editor-actions :deep(.v-btn){min-height:44px}
.variant-actions-bar{flex-wrap:wrap}
.variant-actions-bar :deep(.v-btn){min-height:44px}
@media(max-width:640px){.editor-section .fields-3col{grid-template-columns:1fr}.variant-actions-bar :deep(.v-btn){width:100%}}
.packdee-record-list :deep(.packdee-record-card){align-content:start}@media(max-width:400px){.catalog-stock-action{min-width:44px;padding-inline:8px}.catalog-stock-label{display:none}.catalog-stock-action :deep(.v-btn__prepend){margin-inline:0}}
.variant-row-actions{display:flex;flex-wrap:wrap;gap:4px;align-items:center}.variant-sale-toggle{display:inline-flex;align-items:center;gap:3px;min-height:44px;padding:4px 6px;border:1px solid var(--color-border-subtle);border-radius:8px;color:rgb(var(--v-theme-primary));font-size:12px}@media(max-width:640px){.variant-row-actions{grid-column:1/-1;justify-content:space-between}}.variant-sale-toggle.closed{color:var(--color-text-muted,#64748b);background:var(--color-surface-muted,#f1f5f9)}
</style>
