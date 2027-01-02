import { catalogGrossMargin, scopedAdKey } from '~/utils/ad-strategy-evidence'
export interface ProductAdStrategy {
  productId: string
  enabled?: boolean
  targetCost?: number | null // CPA ສູງສຸດ / ຈຸດຄຸ້ມທຶນ (Target CPA)
  grossMargin?: number | null // Gross profit margin %
  scaleMinPurchases?: number | null // ອໍເດີຂັ້ນຕ່ຳເພື່ອ Scale (default 3)
  scaleMaxCPA?: number | null // CPA ສູງສຸດທີ່ອະນຸຍາດໃຫ້ Scale
  scaleMaxDailyBudgetCap?: number | null // ເພດານງົບສູງສຸດຕໍ່ມື້ (Daily Budget Cap)
  stopMinSpend?: number | null // ໃຊ້ງົບຮອດເທົ່າໃດແລ້ວບໍ່ມີອໍເດີໃຫ້ຢຸດ (Stop-loss spend)
  updatedAt?: string
  currency?: string
}

export function useProductAdStrategy() {
  const {activeAccount,user,can}=useAuth()
  const productStrategies = ref<Record<string, ProductAdStrategy>>({})
  const loadedKey=ref<string|null>(null)
  const key=(account?:string)=>scopedAdKey('product-strategy',activeAccount.value?.id,user.value?.id,account)
  const permitted=()=>can('analytics:read')
  watch(()=>[activeAccount.value?.id,user.value?.id],()=>{productStrategies.value={};loadedKey.value=null})

  function loadStrategies(adAccountId?: string) {
    productStrategies.value={}
    loadedKey.value=permitted()?key(adAccountId):null
    if(!import.meta.client||!loadedKey.value)return
    try {
      const raw=localStorage.getItem(loadedKey.value)
      const parsed=raw?JSON.parse(raw):{}
      if(parsed&&typeof parsed==='object'&&!Array.isArray(parsed))productStrategies.value=parsed
    }catch{}
  }
  function saveStrategies(adAccountId?: string) {
    const current=key(adAccountId)
    if(!import.meta.client||!permitted()||!current||loadedKey.value!==current)return false
    try{localStorage.setItem(current, JSON.stringify(productStrategies.value));return true}catch{return false}
  }
  function getStrategy(productId: string): ProductAdStrategy | undefined {
    return permitted()?productStrategies.value[productId]:undefined
  }
  function setStrategy(productId: string, strategy: Partial<ProductAdStrategy>, adAccountId?: string) {
    if(!permitted()||!loadedKey.value||loadedKey.value!==key(adAccountId))throw new Error('Strategy scope changed')
    productStrategies.value[productId] = {
      ...(productStrategies.value[productId] || { productId }),
      ...strategy,productId,updatedAt: new Date().toISOString(),
    }
    if(!saveStrategies(adAccountId))throw new Error('Strategy could not be saved')
  }
  // Only the catalog gross margin can be computed from price and recorded COGS.
  // CPA/stop-loss/budget require actual FX, VAT, returns, fees and user limits.
  // Opening the form or calculating is never a save or activation.
  function autoCalculate(product: { id: string; price?: string; salePrice?: number | null; cost?: number | null; currency?: string; variants?:string }, adCurrency?:string): ProductAdStrategy {
    return {productId:product.id,currency:adCurrency||product.currency,enabled:false,
      targetCost:null,grossMargin:catalogGrossMargin(product),scaleMinPurchases:3,
      scaleMaxCPA:null,scaleMaxDailyBudgetCap:null,stopMinSpend:null}
  }

  return {productStrategies,loadStrategies,saveStrategies,getStrategy,setStrategy,autoCalculate}
}
