/** IME composition Enter confirms a character, not a message. */
export function canSubmitComposer(event:{key:string;isComposing?:boolean;keyCode?:number;shiftKey?:boolean}){
  return event.key==='Enter'&&!event.isComposing&&event.keyCode!==229&&!event.shiftKey
}
/** A successful send must not erase edits made while the request was pending. */
export function shouldClearComposerDraft(current:string,original:string,explicitCode:boolean){
  return !explicitCode&&current===original
}
