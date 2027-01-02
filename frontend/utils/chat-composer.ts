/** IME composition Enter confirms a character, not a message. */
export function canSubmitComposer(event:{key:string;isComposing?:boolean;keyCode?:number;shiftKey?:boolean}){
  return event.key==='Enter'&&!event.isComposing&&event.keyCode!==229&&!event.shiftKey
}
/** A successful send must not erase edits made while the request was pending. */
export function shouldClearComposerDraft(current:string,original:string,explicitCode:boolean){
  return !explicitCode&&current===original
}

/** Serialize within one conversation, never across independent customers. */
export function createConversationSendQueue(){
 const tails=new Map<string,Promise<void>>()
 return (key:string,job:()=>Promise<void>)=>{
  const next=(tails.get(key)||Promise.resolve()).catch(()=>{}).then(job)
  tails.set(key,next)
  void next.finally(()=>{if(tails.get(key)===next)tails.delete(key)}).catch(()=>{})
  return next
 }
}
