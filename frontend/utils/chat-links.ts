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
