// Optional chat catalogs must not crash or silently turn a malformed response
// into an authoritative empty collection. Never render a partially valid list.
type CatalogKind='replies'|'products'|'warehouses'|'team'|'channels'
type RecordValue=Record<string,unknown>
const object=(v:unknown):v is RecordValue=>!!v&&typeof v==='object'&&!Array.isArray(v)
const string=(v:unknown):v is string=>typeof v==='string'&&v.trim().length>0
const optionalString=(v:unknown)=>v==null||typeof v==='string'
export function chatTeamUserId(row:unknown):string{
 if(!object(row))return ''
 return object(row.user)&&string(row.user.id)?row.user.id:string(row.userId)?row.userId:string(row.id)?row.id:''
}
function validRow(kind:CatalogKind,row:unknown):boolean{
 if(!object(row))return false
 if(kind==='team')return !!chatTeamUserId(row)
 if(!string(row.id))return false
 if(kind==='replies')return string(row.name)&&optionalString(row.code)&&(row.items==null||Array.isArray(row.items))
 if(kind==='products')return string(row.name)&&[row.code,row.colors,row.sizes,row.price,row.currency].every(optionalString)&&
  (row.salePrice==null||typeof row.salePrice==='number'&&Number.isFinite(row.salePrice))
 if(kind==='warehouses')return string(row.name)
 return [row.name,row.phoneNumber,row.category].every(optionalString)
}
export function verifiedChatCatalog<T>(raw:unknown,kind:CatalogKind):T[]|null{
 const list=kind==='replies'||kind==='team'?raw:object(raw)?raw.items:undefined
 if(!Array.isArray(list)||!list.every(row=>validRow(kind,row)))return null
 const ids=list.map(row=>kind==='team'?chatTeamUserId(row):row.id)
 if(new Set(ids).size!==ids.length)return null
 return list as T[]
}
export function explicitChatCode(text:string):boolean{
 return /^[/#!:]+[^\s]+$/.test(text.trim())
}
