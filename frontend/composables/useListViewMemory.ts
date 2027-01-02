// Browser-session list state, scoped to an exact actor and workspace. Never
// cache transactional forms, pending checkout payloads, or private records.
export function useListViewMemory<T>(page:string,read:()=>T,apply:(value:T)=>void|boolean,neutralQueries:readonly string[]=[],deferScroll=false){
 const {activeAccount,user}=useAuth()
 const route=useRoute()
 const memory=useState<Record<string,{value:unknown;scroll:number}>>('packdee:list-view-memory',()=>({}))
 const key=()=>activeAccount.value?.id&&user.value?.id!=null?[String(user.value.id),activeAccount.value.id,page].join(':'):''
 let mountedKey=''
 let pendingScroll:{key:string;path:string;top:number}|undefined
 async function restoreScroll(){
  const saved=pendingScroll;pendingScroll=undefined
  if(!saved)return
  await nextTick()
  requestAnimationFrame(()=>{if(key()===saved.key&&route.path===saved.path&&saved.top>0)window.scrollTo({top:saved.top,behavior:'instant'})})
 }
 onMounted(async()=>{
  mountedKey=key()
  // Links with an explicit drill-down take precedence over remembered filters.
  if(!mountedKey||Object.keys(route.query).some(k=>!neutralQueries.includes(k)))return
  const saved=memory.value[mountedKey]
  if(!saved)return
  const path=route.path
  if(apply(saved.value as T)===false)return
  pendingScroll={key:mountedKey,path,top:saved.scroll}
  if(!deferScroll)await restoreScroll()
 })
 onBeforeUnmount(()=>{
  if(!mountedKey||key()!==mountedKey)return
  memory.value[mountedKey]={value:read(),scroll:window.scrollY}
 })
 return {restoreScroll}
}
