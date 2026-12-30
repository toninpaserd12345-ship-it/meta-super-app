// Platform recipient IDs can repeat across business Pages. Keep the owner
// channel identity in every UI key and use the raw sender only on scoped APIs.
export function conversationKey(pageId:string,senderId:string):string{
 return JSON.stringify([pageId||'',senderId||''])
}
export function platformLabel(platform?:string):string{
 return ({facebook:'Facebook Page',whatsapp:'WhatsApp',instagram:'Instagram'} as Record<string,string>)[platform||'']||'Unknown channel'
}
