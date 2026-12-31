export type PendingChatOrder={workspace:string;actor:string;conversation:string;payload:Record<string,unknown>;reservationClosed?:boolean}
export const chatOrderKey=(workspace:string,actor:string)=>'packdee:pending-chat-order:'+encodeURIComponent(workspace)+':'+encodeURIComponent(actor)
export function restoreChatOrder(raw:string|null,workspace:string,actor:string):PendingChatOrder|null{
 if(!raw)return null
 const p=JSON.parse(raw) as PendingChatOrder
 if(p.workspace!==workspace||p.actor!==actor||p.payload?.confirmed!==true||typeof p.payload.requestKey!=='string'||!p.payload.requestKey||typeof p.payload.pageId!=='string'||!p.payload.pageId||typeof p.payload.senderId!=='string'||!p.payload.senderId||p.conversation!==JSON.stringify([p.payload.pageId,p.payload.senderId])||!Array.isArray(p.payload.items)||!p.payload.items.length)throw new Error('Invalid pending chat order')
 return p
}
