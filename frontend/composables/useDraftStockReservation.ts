type HoldLine = {productId:string;color?:string;size?:string;quantity:number}
type HeldDraft = {id:string;warehouseId:string;state:string;expiresAt:string}
type Attempt = {workspace:string;key:string;fingerprint:string}
const holdPath='/api/proxy/api/v1/stock-reservations'

// One draft hold per editor. An uncertain POST retains its key for retry;
// release is idempotent and server expiry is the fallback on disconnect.
export function useDraftStockReservation(){
 const hold=ref<HeldDraft>()
 const busy=ref(false)
 let attempt:Attempt|undefined
 let generation=0
 async function sendRelease(a:Attempt){
  try{await $fetch(holdPath+'/'+encodeURIComponent(a.key),{method:'DELETE',retry:0,headers:{'X-Packdee-Workspace':a.workspace}});return true}
  catch(e:any){return (e?.statusCode||e?.response?.status)===404}
 }
 async function release(){
  const a=attempt
  generation++
  if(!a){hold.value=undefined;return true}
  busy.value=true
  try{
   const ok=await sendRelease(a)
   if(ok&&attempt===a){attempt=undefined;hold.value=undefined}
   return ok
  }finally{busy.value=false}
 }
 async function acquire(workspace:string,warehouseId:string,items:HoldLine[]){
  if(busy.value||!workspace||!warehouseId||!items.length)return undefined
  const safe=items.map(i=>({productId:i.productId,color:i.color||'',size:i.size||'',quantity:i.quantity}))
  const fingerprint=JSON.stringify({warehouseId,items:safe})
  if(attempt&&(attempt.workspace!==workspace||attempt.fingerprint!==fingerprint||hold.value&&Date.parse(hold.value.expiresAt)<=Date.now())){
   if(!await release())throw new Error('Release the previous draft or wait for its expiry.')
  }
  const a=attempt??{workspace,key:crypto.randomUUID(),fingerprint};attempt=a
  const n=++generation
  busy.value=true
  try{
   const result=await $fetch<HeldDraft>(holdPath,{method:'POST',retry:0,headers:{'X-Packdee-Workspace':workspace},body:{requestKey:a.key,warehouseId,items:safe}})
   if(n!==generation){void sendRelease(a);return undefined}
   hold.value=result
   return result
  }catch(e:any){
   const status=e?.statusCode||e?.response?.status
   if(status===400||status===403||status===409){attempt=undefined;hold.value=undefined}
   throw e
  }finally{busy.value=false}
 }
 function forget(){generation++;attempt=undefined;hold.value=undefined}
 onScopeDispose(()=>{if(import.meta.client&&attempt)void sendRelease(attempt)})
 return {hold,busy,acquire,release,forget}
}
