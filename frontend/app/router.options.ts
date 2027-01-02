import type { RouterConfig } from 'nuxt/schema'

// Nuxt reinstalls its configured router options after hydration. Keep scroll
// restoration here, not in a plugin that is silently replaced.
export default <RouterConfig>{
 scrollBehavior(to,from,saved){
  if(!import.meta.client)return false
  const nuxt=useNuxtApp()
  const router=useRouter()
  const {memory,scope}=nuxt.runWithContext(()=>useAppNavigation()) as ReturnType<typeof useAppNavigation>
  const intent=memory.value.tabIntent
  memory.value.tabIntent=null
  if(to.path==='/checkout'||to.path==='/product-info')return {left:0,top:0}
  const remembered=scope()&&memory.value.scope===scope()&&intent===to.fullPath?memory.value.scroll[to.fullPath]:undefined
  const restore=saved||remembered
  if(to.path===from.path&&!restore)return false
  if((typeof to.meta.scrollToTop==='function'?to.meta.scrollToTop(to,from):to.meta.scrollToTop)===false&&!restore)return false
  const position=restore||{left:0,top:0}
  // Async lists may render after Nuxt's loading hook. Do not restore to a
  // clamped zero while the list is still short. Cancel on navigation or user input.
  return new Promise(resolve=>{
   let finished=false,frame=0,timer:ReturnType<typeof setTimeout>,unhook:()=>void=()=>{}
   const events=['wheel','touchstart','pointerdown','keydown'] as const
   const cancel=()=>done(false)
   function done(value:typeof position|false){
    if(finished)return
    finished=true;clearTimeout(timer);cancelAnimationFrame(frame);unhook()
    for(const event of events)window.removeEventListener(event,cancel)
    resolve(value)
   }
   function check(){
    if(router.currentRoute.value.fullPath!==to.fullPath){done(false);return}
    if((position.top||0)<=Math.max(0,document.documentElement.scrollHeight-window.innerHeight)+1){done(position);return}
    frame=requestAnimationFrame(check)
   }
   for(const event of events)window.addEventListener(event,cancel,{passive:true,once:true})
   timer=setTimeout(()=>done(router.currentRoute.value.fullPath===to.fullPath?position:false),1200)
   if(to.path===from.path){frame=requestAnimationFrame(check);return}
   unhook=nuxt.hooks.hookOnce('page:loading:end',()=>{cancelAnimationFrame(frame);frame=requestAnimationFrame(check)})
   // On a different page, do not restore against the old document. The
   // bounded timer also covers a cached page that completed before the hook.
  })
 }
}
