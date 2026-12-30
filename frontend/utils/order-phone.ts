const compact=(value:string)=>value.trim().replace(/[\s()-]/g,'')
export function isUsableContactPhone(value:string):boolean{
 const number=compact(value)
 return /^\+?\d{7,15}$/.test(number)&&/[1-9]/.test(number)
}
// The domestic carrier accepts a 7/8-digit local subscriber. Preserve
// prefixes for the order display; strip them only for the carrier wire field.
export function anousithNationalPhone(value:string):string{
 let n=compact(value)
 if(n.startsWith('+856'))n=n.slice(4)
 else if(n.startsWith('00856'))n=n.slice(5)
 else if(n.startsWith('856')&&n.length>=10)n=n.slice(3)
 if((n.startsWith('020')&&n.length===11)||(n.startsWith('030')&&n.length===10))n=n.slice(1)
 return n
}
export function anousithSubscriber(value:string):string{
 let n=anousithNationalPhone(value)
 if((n.startsWith('20')&&n.length===10)||(n.startsWith('30')&&n.length===9))n=n.slice(2)
 return /^\d{7,8}$/.test(n)&&/[1-9]/.test(n)?n:''
}
export function validOrderPhone(value:string,courier:string|undefined):boolean{
 return courier==='Anousith Express'?!!anousithSubscriber(value):isUsableContactPhone(value)
}
