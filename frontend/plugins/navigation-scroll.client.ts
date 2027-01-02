import {homeDestination} from "~/config/navigation"
// Preserve read position on same-workspace tab switches and browser Back.
export default defineNuxtPlugin(()=>{
 const router=useRouter()
 const {memory,scope}=useAppNavigation()
 const {workspaceHistoryFloor,can}=useAuth()
 router.beforeEach((to,from)=>{
  // Browser Back can still reference an older workspace in the same tab.
  // Replace that entry with this workspace's home; never load its old query.
  const state=router.options.history.state
  if(scope()&&workspaceHistoryFloor.value!==null&&typeof state.position==='number'&&state.position<workspaceHistoryFloor.value&&state.current===to.fullPath){
   workspaceHistoryFloor.value=state.position
   const target=homeDestination(can)||'/'
   if(to.fullPath!==target)return {path:target,replace:true}
  }
  if(!scope()||memory.value.scope!==scope()||!memory.value.current)return
  if(from.fullPath!==memory.value.current)return
  memory.value.scroll[from.fullPath]={left:window.scrollX,top:window.scrollY}
  const keys=Object.keys(memory.value.scroll)
  if(keys.length>100)delete memory.value.scroll[keys[0]!]
 })
})
