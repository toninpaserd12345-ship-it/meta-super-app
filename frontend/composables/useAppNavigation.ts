import {homeDestination,navigationAllowed,safeBackTarget,sameAppHistory} from '~/config/navigation'
type NavMemory={scope:string;current:string|null;entries:Record<number,string>;tabs:Record<string,string>;scroll:Record<string,{left:number;top:number}>;tabIntent:string|null}
const newMemory=(scope:string):NavMemory=>({scope,current:null,entries:{},tabs:{},scroll:{},tabIntent:null})
const roots=['/','/orders','/live-chat','/pos','/products','/warehouses','/orders/finance','/orders/customers','/orders/operations','/leads','/meta-pages','/replies','/auto-replies']
export function useAppNavigation(){
 const route=useRoute(),router=useRouter()
 const {activeAccount,user,can}=useAuth()
 const memory=useState<NavMemory>('packdee:app-navigation-v2',()=>newMemory(''))
 const scope=()=>activeAccount.value?.id&&user.value?.id!=null?activeAccount.value.id+':'+user.value.id:''
 function observe(){
  const key=scope()
  if(memory.value.scope!==key)memory.value=newMemory(key)
  if(!key||!navigationAllowed(route.fullPath,can))return
  const state=router.options.history.state
  if(import.meta.client&&typeof state.position==='number'&&state.current===route.fullPath){
   memory.value.entries[state.position]=route.fullPath
   const positions=Object.keys(memory.value.entries).map(Number).sort((a,b)=>a-b)
   for(const p of positions.slice(0,Math.max(0,positions.length-100)))delete memory.value.entries[p]
  }
  memory.value.current=route.fullPath
  if(route.path==='/orders/owner-overview')memory.value.tabs['/']=route.fullPath
  if(roots.includes(route.path)){
   if(route.path==='/'&&homeDestination(can)&&route.query.view!=='setup')return
   // A POS receipt or deep-linked order editor is a separate task, not an Orders tab.
   if(route.path==='/orders'&&route.query.view==='bills'&&route.query.origin==='pos')return
   const q=new URLSearchParams()
   const allowed=route.path==='/orders'?['view','carrier','origin','report','from','through','currency','channel','warehouse','work','before','followup']:route.path==='/live-chat'?['c']:route.path==='/products'?['stock','stockLocation']:route.path==='/orders/finance'?['from','through','currency']:[]
   for(const k of allowed){const v=route.query[k];if(typeof v==='string'&&v)q.set(k,v)}
   const text=q.toString()
   memory.value.tabs[route.path]=route.path+(text?'?'+text:'')
  }
 }
 function tabTarget(root:string,isActive:boolean){
  const canonical=root==='/'?homeDestination(can)||'/':root
  if(isActive&&(route.path===canonical||root==='/'&&route.path==='/orders/owner-overview')&&!(route.path==='/orders'&&route.query.order))return route.fullPath
  if(isActive||memory.value.scope!==scope())return canonical
  const target=memory.value.tabs[root]||canonical
  return navigationAllowed(target,can)?target:canonical
 }
 function markTab(destination:string){if(import.meta.client&&memory.value.scope===scope())memory.value.tabIntent=destination===route.fullPath?null:destination}
 function back(fallback?:string){
  const state=router.options.history.state
  const prev=typeof state.position==='number'?memory.value.entries[state.position-1]:undefined
  if(import.meta.client&&memory.value.scope===scope()&&prev&&sameAppHistory(state.back,prev,route.fullPath)&&navigationAllowed(prev,can)){
    router.back();return
  }
  return router.replace(safeBackTarget(route.path,fallback,can))
 }
 return {memory,scope,observe,tabTarget,markTab,back}
}
