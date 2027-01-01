// Only generated Packdee order events are reformatted; customer messages are
// never rewritten and the saved money or tracking number is unchanged.
export function displayOrderNotice(text:string,type:string,platform:string):string {
 if(type!=='order_created'||platform!=='system')return text
 const m=/^(?:⚡\s*)?(ອໍເດີໃໝ່\s+ORD-[A-Z0-9-]+:\s*)([0-9]+(?:\.[0-9]+)?)\s+(LAK|THB|USD)$/.exec(text)
 if(!m)return text
 const n=Number(m[2]);if(!Number.isFinite(n))return text
 return m[1]+n.toLocaleString('en-US',{maximumFractionDigits:m[3]==='LAK'?0:2})+' '+m[3]
}
