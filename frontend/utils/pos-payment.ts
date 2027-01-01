/** Exact POS currency units: Kip has no minor fraction; THB/USD have cents. */
export function posMoneyMinor(value:unknown,currency:string):number|null {
 const scale=currency==='LAK'?1:currency==='THB'||currency==='USD'?100:0
 if(!scale||typeof value!=='number'||!Number.isFinite(value)||value<0)return null
 const raw=value*scale,minor=Math.round(raw)
 return Number.isSafeInteger(minor)&&minor<=1e13&&Math.abs(raw-minor)<0.00001?minor:null
}
export function posAmounts(lines:{quantity:number;unitPrice:number}[],discount:unknown,currency:string){
 const reduction=posMoneyMinor(discount===''?0:discount,currency)
 let subtotal=0
 if(reduction===null||!lines.length||lines.length>30)return null
 for(const line of lines){
  const unit=posMoneyMinor(line.unitPrice,currency)
  if(unit===null||unit<=0||!Number.isSafeInteger(line.quantity)||line.quantity<=0)return null
  subtotal+=unit*line.quantity
  if(!Number.isSafeInteger(subtotal)||subtotal>1e13)return null
 }
 if(reduction>subtotal)return null
 return {subtotal,discount:reduction,total:subtotal-reduction}
}
export function posPaymentReady(amounts:ReturnType<typeof posAmounts>,currency:string,method:string,tender:unknown,reference:string):boolean{
 if(!amounts)return false
 if(method==='transfer')return !!reference.trim()&&reference.trim().length<=120
 const received=posMoneyMinor(tender,currency)
 return method==='cash'&&received!==null&&received>=amounts.total
}
