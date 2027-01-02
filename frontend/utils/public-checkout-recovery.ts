export type PublicCheckoutOption={Color:string;Size:string;Quantity:number;Price:number}
export type PublicCheckoutOffer={name:string;currency:string;options:PublicCheckoutOption[]}
export const validCheckoutToken=(v:unknown):v is string=>typeof v==='string'&&/^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/.test(v)
export function readCheckoutOffer(v:unknown):PublicCheckoutOffer|null{
 if(!v||typeof v!=='object')return null
 const r=v as Partial<PublicCheckoutOffer>
 if(typeof r.name!=='string'||!['LAK','THB','USD'].includes(r.currency||'')||!Array.isArray(r.options))return null
 const seen=new Set<string>()
 const options:PublicCheckoutOption[]=[]
 for(const o of r.options){
  if(!o||typeof o.Color!=='string'||typeof o.Size!=='string'||!Number.isSafeInteger(o.Quantity)||o.Quantity<=0||typeof o.Price!=='number'||!Number.isFinite(o.Price)||o.Price<=0)return null
  const key=JSON.stringify([o.Color,o.Size]);if(seen.has(key))return null;seen.add(key)
  options.push({Color:o.Color,Size:o.Size,Quantity:o.Quantity,Price:o.Price})
 }
 return {name:r.name,currency:r.currency!,options}
}
export function recoveredSelection(offer:PublicCheckoutOffer,prior:PublicCheckoutOption|undefined,quantity:number){
 const index=prior?offer.options.findIndex(o=>o.Color===prior.Color&&o.Size===prior.Size):-1
 const chosen=offer.options[index]
 return {index,quantity:chosen?Math.max(1,Math.min(100,chosen.Quantity,Number.isInteger(quantity)?quantity:1)):1}
}
