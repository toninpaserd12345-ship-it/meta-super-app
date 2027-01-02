// Preserve read position on same-workspace tab switches and browser Back.
export default defineNuxtPlugin(()=>{
 const router=useRouter()
 const {memory,scope}=useAppNavigation()
 router.beforeEach((_to,from)=>{
  if(!scope()||memory.value.scope!==scope()||!memory.value.current)return
  if(from.fullPath!==memory.value.current)return
  memory.value.scroll[from.fullPath]={left:window.scrollX,top:window.scrollY}
  const keys=Object.keys(memory.value.scroll)
  if(keys.length>100)delete memory.value.scroll[keys[0]!]
 })
})
