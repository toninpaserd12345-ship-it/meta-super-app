// Prevent unsent text leaking into a different conversation or workspace.
// In-memory only: no customer message contents persisted to localStorage.
export type ComposerScope={workspace:string;actor:string;conversation:string}
export function createScopedComposerDrafts(limit=50){
 let current:ComposerScope|undefined
 const drafts=new Map<string,string>()
 const key=(s:ComposerScope)=>JSON.stringify([s.workspace,s.actor,s.conversation])
 const valid=(s:ComposerScope)=>!!(s.workspace&&s.actor&&s.conversation)
 function switchConversation(next:ComposerScope,text:string):string{
  if(current&&key(current)===key(next))return text
  const sameIdentity=!!current&&!!next.workspace&&!!next.actor&&current.workspace===next.workspace&&current.actor===next.actor
  if(!sameIdentity)drafts.clear()
  else if(current&&valid(current)){
    const prior=key(current)
    drafts.delete(prior)
    if(text.trim())drafts.set(prior,text)
    while(drafts.size>limit)drafts.delete(drafts.keys().next().value!)
  }
  current={...next}
  if(!valid(next))return ''
  const nextKey=key(next)
  const restored=drafts.get(nextKey)||''
  drafts.delete(nextKey)
  return restored
 }
 function clear(){drafts.clear();current=undefined}
 return {switchConversation,clear}
}
