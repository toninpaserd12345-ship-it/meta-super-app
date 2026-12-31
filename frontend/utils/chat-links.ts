export type ChatTextPart={text:string;url?:string;host?:string}
export function splitChatLinks(value:string):ChatTextPart[]{
 const raw=String(value||''),parts:ChatTextPart[]=[]
 const re=/https?:\/\/[^\s<>"']+/gi
 let offset=0
 for(const match of raw.matchAll(re)){
  const start=match.index??0
  if(start>offset)parts.push({text:raw.slice(offset,start)})
  const candidate=match[0],url=candidate.replace(/[.,!?;:]+$/,'')
  try{
   const parsed=new URL(url)
   if(!['https:','http:'].includes(parsed.protocol)||!parsed.hostname||parsed.username||parsed.password)throw Error()
   parts.push({text:url,url:parsed.href,host:parsed.hostname})
   if(candidate.length>url.length)parts.push({text:candidate.slice(url.length)})
  }catch{parts.push({text:candidate})}
  offset=start+candidate.length
 }
 if(offset<raw.length)parts.push({text:raw.slice(offset)})
 return parts
}

// Only one explicit HTTPS link can be sent as a native CTA. Preserve the
// original text URL for exact server validation, not URL parser normalization.
export function singleNativeChatLink(message:string):{url:string;host:string}|undefined{
 const raw=message.match(/https?:\/\/[^\s<>"']+/gi)||[]
 if(raw.length!==1||Array.from(message).length>640)return undefined
 const links=splitChatLinks(message).filter(part=>part.url)
 const link=links[0]
 if(links.length!==1||!link?.url||!link.host||!link.url.startsWith('https://')||link.text.length>2048)return undefined
 return {url:link.text,host:link.host}
}
