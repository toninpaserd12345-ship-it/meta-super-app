import type { ItemsResponse, WarehouseStock } from '~/types/automation'

// Fresh, tenant-scoped location balances. Missing rows mean zero, not unlimited.
// Fetch only selected SKUs; the checkout transaction is the final authority.
export function useCartStock() {
  const { activeAccount } = useAuth()
  const balances = ref<Record<string, number>>({})
  const skuBalances=ref<Record<string,Record<string,number>>>({})
  const configured=ref<string[]>([])
  const loading = ref(false)
  const failed = ref(false)
  let generation = 0
  async function refresh(ids: string[], warehouse: string) {
    const n = ++generation
    const account = activeAccount.value?.id
    balances.value = {};skuBalances.value={};configured.value=[]
    failed.value = false
    loading.value = !!warehouse && ids.length > 0
    if (!loading.value || !account) { loading.value = false; return }
    try {
      const rows = await Promise.all([...new Set(ids.filter(Boolean))].map(async id => {
        const data = await $fetch<ItemsResponse<WarehouseStock>>('/api/proxy/api/v1/products/'+encodeURIComponent(id)+'/stock',{retry:0,headers:{'X-Packdee-Workspace':account}})
        const row=data.items.find(s=>s.warehouseId===warehouse)
        const sku=row?.availableSkuStock||row?.skuStock
        return [id,row?.availableQuantity??row?.quantity??0,sku?JSON.parse(sku):null,!!row] as const
      }))
      if(n===generation&&account===activeAccount.value?.id){balances.value=Object.fromEntries(rows.map(([id,total])=>[id,total]));skuBalances.value=Object.fromEntries(rows.filter(r=>!!r[2]).map(([id,_,sku])=>[id,sku]));configured.value=rows.filter(r=>r[3]).map(r=>r[0])}
    } catch { if(n===generation) failed.value=true }
    finally { if(n===generation) loading.value=false }
  }
  async function refreshLocation(warehouse:string) {
    const n=++generation,account=activeAccount.value?.id
    balances.value={};skuBalances.value={};configured.value=[];failed.value=false;loading.value=!!warehouse&&!!account
    if(!loading.value)return
    try{
      const data=await $fetch<ItemsResponse<WarehouseStock>>('/api/proxy/api/v1/warehouses/'+encodeURIComponent(warehouse)+'/stock',{retry:0,headers:{'X-Packdee-Workspace':account!}})
      const rows=data.items||[]
      if(n!==generation||account!==activeAccount.value?.id)return
      balances.value=Object.fromEntries(rows.map(r=>[r.productId,r.availableQuantity??r.quantity]))
      skuBalances.value=Object.fromEntries(rows.filter(r=>r.availableSkuStock||r.skuStock).map(r=>[r.productId,JSON.parse((r.availableSkuStock||r.skuStock)!)]))
      configured.value=rows.map(r=>r.productId)
    }catch{if(n===generation)failed.value=true}
    finally{if(n===generation)loading.value=false}
  }
  const skuKey=(color?:string,size?:string)=>JSON.stringify([color==="-"?"":color||"",size==="-"?"":size||""])
  function available(line:{productId:string;color?:string;size?:string}) {
    if(loading.value||failed.value)return undefined
    const total=balances.value[line.productId]
    if(total===undefined)return undefined
    const variants=skuBalances.value[line.productId]
    if(variants)return Math.max(0,Math.min(total,variants[skuKey(line.color,line.size)]??0))
    // Never present a product-wide balance as the balance for a specific SKU.
    if(skuKey(line.color,line.size)!==skuKey())return undefined
    return total
  }
  function check(lines:{productId:string;quantity:number;color?:string;size?:string}[]) {
    if(loading.value||failed.value||lines.some(row=>available(row)===undefined||!Number.isInteger(row.quantity)||row.quantity<=0)) return false
    const qty:Record<string,number>={}
    for(const row of lines) qty[row.productId]=(qty[row.productId]||0)+Number(row.quantity)
    const sku:Record<string,Record<string,number>>={}
    for(const row of lines)if(skuBalances.value[row.productId]){const k=skuKey(row.color,row.size);const group=sku[row.productId]??(sku[row.productId]={});group[k]=(group[k]||0)+Number(row.quantity)}
    return Object.entries(qty).every(([id,n])=>Number.isInteger(n)&&n>0&&(balances.value[id]??-1)>=n)&&Object.entries(sku).every(([id,group])=>Object.entries(group).every(([k,n])=>(skuBalances.value[id]?.[k]??-1)>=n))
  }
  watch(()=>activeAccount.value?.id,()=>{generation++;balances.value={};skuBalances.value={};configured.value=[];loading.value=false;failed.value=false})
  return {balances,skuBalances,configured,skuKey,available,loading,failed,refresh,refreshLocation,check}
}
