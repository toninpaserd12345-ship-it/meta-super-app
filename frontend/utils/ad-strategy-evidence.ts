// The catalog is not a realized profit statement. Never invent a price,
// exchange rate, VAT, margin, CPA, or spending cap when evidence is absent.
export type StrategyProduct={id:string; salePrice?:number|null; cost?:number|null; currency?:string; variants?:string}
export function sameKnownCurrency(a?:string,b?:string):boolean{
 const x=String(a||'').toUpperCase(),y=String(b||'').toUpperCase()
 return /^[A-Z]{3}$/.test(x)&&x===y
}
export function verifiedCatalogPrice(product?:StrategyProduct):number|null{
 if(!product||typeof product.salePrice!=='number'||!Number.isFinite(product.salePrice)||product.salePrice<=0)return null
 // A single catalog estimate may use the minimum explicitly priced variant.
 let price=product.salePrice
 if(product.variants){
  try{const variants=JSON.parse(product.variants);if(!Array.isArray(variants))return null
   for(const v of variants){if(!v||typeof v!=='object')return null
    if(v.price!=null){if(typeof v.price!=='number'||!Number.isFinite(v.price)||v.price<=0)return null;price=Math.min(price,v.price)}}
  }catch{return null}
 }
 return price
}
export function catalogGrossMargin(product:StrategyProduct):number|null{
 const price=verifiedCatalogPrice(product),cost=product.cost
 if(price==null||typeof cost!=='number'||!Number.isFinite(cost)||cost<0)return null
 return Math.round((price-cost)/price*10000)/100
}
export function scopedAdKey(kind:string,workspace?:string,actor?:string|number,account?:string):string|null{
 if(!workspace||actor==null||String(actor)==='')return null
 return 'packdee.ads.v2:'+JSON.stringify([kind,workspace,String(actor),account||'catalog'])
}

type BudgetRow={entityType:string;entityId:string;adSetId?:string;campaignId?:string;dailyBudget?:number;dailyBudgetOwnerId?:string;dailyBudgetOwnerType?:string}
export function verifiedBudgetTarget(row:BudgetRow,currency:string){
 const scale=currency==='LAK'?1:currency==='USD'||currency==='THB'?100:0
 const id=row.dailyBudgetOwnerId,type=row.dailyBudgetOwnerType,raw=row.dailyBudget
 if(!scale||!id||(type!=='campaign'&&type!=='adset')||typeof raw!=='number'||!Number.isSafeInteger(raw)||raw<=0)return null
 const expected=type===row.entityType?row.entityId:type==='campaign'?row.campaignId:row.adSetId
 if(id!==expected)return null
 return {id,type,raw,scale,amount:raw/scale}
}
