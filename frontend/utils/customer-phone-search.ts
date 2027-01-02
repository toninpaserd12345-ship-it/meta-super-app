// Match only normalized variants already present in the authorized contact
// list, mirroring the backend’s 7-digit Lao landline / 8-digit mobile aliases.
// This is a list filter, never a server-side suffix lookup or identity merge.
export function matchesCustomerPhone(canonical:string,query:string):boolean {
 const clean=query.trim().replace(/[\s()-]/g,'')
 if(!/^\+?\d+$/.test(clean))return false
 const n=clean.replace(/^\+/,'')
 const phone=canonical.replace(/\D/g,'')
 if(!/[1-9]/.test(phone))return false
 const typ=/^\d{8}$/.test(phone)?'20':/^\d{7}$/.test(phone)?'30':''
 const aliases=typ?[phone,typ+phone,'0'+typ+phone,'856'+typ+phone,'00856'+typ+phone]:[phone]
 return aliases.some(v=>v.includes(n))
}
