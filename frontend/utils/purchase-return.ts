export type PurchaseReturnItem={quantity:number;received:number;returned:number;landedTotal:number}
export function purchaseReturnLimits(item:PurchaseReturnItem|undefined,quantity:number,outstanding:number){
 const values=item?[item.quantity,item.received,item.returned||0,item.landedTotal,quantity,outstanding]:[]
 if(!item||values.some(n=>!Number.isSafeInteger(n)||n<0)||item.quantity<=0||item.received>item.quantity||(item.returned||0)>item.received)return {maxQuantity:0,maxCredit:0,valid:false}
 const returned=item.returned||0,maxQuantity=item.received-returned
 if(quantity<1||quantity>maxQuantity)return {maxQuantity,maxCredit:0,valid:false}
 const basis=BigInt(item.landedTotal),total=BigInt(item.quantity),before=BigInt(returned)
 const returnedCost=Number(basis*(before+BigInt(quantity))/total-basis*before/total)
 return {maxQuantity,maxCredit:Math.min(outstanding,returnedCost),valid:true}
}
