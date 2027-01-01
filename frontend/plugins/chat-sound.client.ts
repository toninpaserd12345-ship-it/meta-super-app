import { alertIncomingMessage,unlockChatSound } from '~/utils/chat-sound'
export default defineNuxtPlugin(()=>{
 const {activeAccount,can}=useAuth();const route=useRoute();let stream:EventSource|undefined
 function connect(){stream?.close();stream=undefined;const id=activeAccount.value?.id;if(!id||!can('pages:read')||route.path==='/live-chat'||route.path==='/leads'||route.path==='/product-info')return
  const es=new EventSource('/api/proxy/api/v1/chat/stream');stream=es
  es.onmessage=e=>{if(activeAccount.value?.id!==id||stream!==es){es.close();return}try{alertIncomingMessage(id,JSON.parse(e.data))}catch{}}
 }
 watch([()=>activeAccount.value?.id,()=>route.path==='/live-chat'||route.path==='/leads'||route.path==='/product-info'],connect,{immediate:true})
 document.addEventListener('pointerdown',unlockChatSound,{passive:true})
 document.addEventListener('keydown',unlockChatSound)
 if(import.meta.hot)import.meta.hot.dispose(()=>{stream?.close();document.removeEventListener('pointerdown',unlockChatSound);document.removeEventListener('keydown',unlockChatSound)})
})
