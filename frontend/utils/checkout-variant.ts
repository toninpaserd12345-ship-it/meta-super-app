type ProductLike={variants?:string;colors?:string;sizes?:string}
type VariantSelection={color:string;size:string}
type Option=VariantSelection & {quantity:number}
const clean=(v:string|undefined)=>v==='-'?'':v||''
export function initialCheckoutVariant(product:ProductLike|undefined,quantity=1,available?:(v:VariantSelection)=>number|undefined):VariantSelection{
 if(!product)return {color:'',size:''}
 let variants:Option[]=[];let hasVariants=false
 try{const rows=JSON.parse(product.variants||'[]');if(Array.isArray(rows)){hasVariants=rows.length>0;variants=rows.filter(v=>!v.disabled).map(v=>({color:clean(v.color),size:clean(v.size),quantity:Number(v.quantity)}))}}catch{}
 const fallback={color:(product.colors||'').split(',').map(v=>v.trim()).filter(Boolean)[0]||'',size:(product.sizes||'').split(',').map(v=>v.trim()).filter(Boolean)[0]||''}
 if(!variants.length)return hasVariants?{color:"",size:""}:fallback
 const availableVariant=variants.find(v=>v.quantity>=quantity&&available&&Number(available(v))>=quantity)
 const inStock=variants.find(v=>v.quantity>=quantity)
 const selected=availableVariant||inStock||variants[0]!
 return {color:selected.color,size:selected.size}
}
