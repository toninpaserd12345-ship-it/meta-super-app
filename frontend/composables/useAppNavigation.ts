import {navigationParent,sameAppHistory} from '~/config/navigation'

type NavMemory={workspace:string;current:string|null;previous:string|null;tabs:Record<string,string>}
const newMemory=(workspace:string):NavMemory=>({workspace,current:null,previous:null,tabs:{}})
const roots=['/','/orders','/live-chat','/pos','/products']
export function useAppNavigation(){
 const route=useRoute(),router=useRouter()
 const {activeAccount}=useAuth()
 const memory=useState<NavMemory>('packdee:app-navigation',()=>newMemory(''))
 const workspace=()=>activeAccount.value?.id||''
 function observe(){
  const key=workspace()
  if(!key||memory.value.workspace!==key)memory.value=newMemory(key)
  if(!key||route.path==='/product-info')return
  if(memory.value.current!==route.fullPath){
   memory.value.previous=memory.value.current
   memory.value.current=route.fullPath
  }
  if(route.path==='/orders/owner-overview')memory.value.tabs['/']=route.fullPath
  if(roots.includes(route.path)){
   // A sale receipt's order query opens a dialog: never reopen that on tab switch.
   const q=new URLSearchParams()
   const allowed=route.path==='/orders'?['view','carrier','origin']:route.path==='/live-chat'?['c']:route.path==='/products'?['stock','stockLocation']:[]
   for(const k of allowed){const v=route.query[k];if(typeof v==='string'&&v)q.set(k,v)}
   const text=q.toString()
   memory.value.tabs[route.path]=route.path+(text?'?'+text:'')
  }
 }
 function tabTarget(root:string,isActive:boolean){
  if(isActive||memory.value.workspace!==workspace())return root
  return memory.value.tabs[root]||root
 }
 function back(fallback?:string){
  const parent=fallback||navigationParent(route.path)||'/'
  const history=router.options.history.state
  if(import.meta.client&&memory.value.workspace===workspace()&&sameAppHistory(history.back,memory.value.previous,route.fullPath)){
    router.back()
    return
  }
  return router.replace(parent)
 }
 return {memory,observe,tabTarget,back}
}
