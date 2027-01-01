// Browser-session list state, scoped to an exact actor and workspace. Never
// cache transactional forms, pending checkout payloads, or private records.
export function useListViewMemory<T>(page:string,read:()=>T,apply:(value:T)=>void,neutralQueries:readonly string[]=[]){
 const {activeAccount,user}=useAuth()
 const route=useRoute()
 const memory=useState<Record<string,{value:unknown;scroll:number}>>('packdee:list-view-memory',()=>({}))
 const key=()=>activeAccount.value?.id&&user.value?.id!=null?[String(user.value.id),activeAccount.value.id,page].join(':'):''
 let mountedKey=''
 onMounted(async()=>{
  mountedKey=key()
  // Links with an explicit drill-down take precedence over remembered filters.
  if(!mountedKey||Object.keys(route.query).some(k=>!neutralQueries.includes(k)))return
  const saved=memory.value[mountedKey]
  if(!saved)return
  const path=route.path
  apply(saved.value as T)
  await nextTick()
  requestAnimationFrame(()=>{
   if(key()===mountedKey&&route.path===path&&saved.scroll>0)window.scrollTo({top:saved.scroll,behavior:'instant'})
  })
 })
 onBeforeUnmount(()=>{
  if(!mountedKey||key()!==mountedKey)return
  memory.value[mountedKey]={value:read(),scroll:window.scrollY}
 })
}
