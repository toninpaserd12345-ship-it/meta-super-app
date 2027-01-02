// Direct carrier summary is a conservative account-wide forecasting cost.
// It is NOT shop-paid expense or a receipt. Do not add linked/rekeyed package
// fees again, and never substitute zero for an unknown provider response.
export function carrierForecastFee(report: {originFeeKip?: number|null; destinationFeeKip?: number|null}|null|undefined): number|null {
 const a=report?.originFeeKip,b=report?.destinationFeeKip
 if(typeof a!=='number'||typeof b!=='number'||!Number.isSafeInteger(a)||!Number.isSafeInteger(b)||a<0||b<0||!Number.isSafeInteger(a+b))return null
 return a+b
}
export function forecastFreight(currency:string, forecast:{shipping:number;anousithShipping?:number;returnFreight:number;anousithReturnFreight?:number;redispatchFreight?:number}|null|undefined, carrierFee:number|null){
 if(!forecast)return null
 const valid=(n:unknown):n is number=>typeof n==='number'&&Number.isSafeInteger(n)&&n>=0
 if(!valid(forecast.shipping)||!valid(forecast.returnFreight)||!valid(forecast.redispatchFreight??0))return null
 if(currency!=='LAK')return {carrier:null,other:forecast.shipping,returnFreight:forecast.returnFreight,redispatch:forecast.redispatchFreight??0,total:forecast.shipping+forecast.returnFreight+(forecast.redispatchFreight??0)}
 if(!valid(carrierFee)||!valid(forecast.anousithShipping)||!valid(forecast.anousithReturnFreight)||forecast.anousithShipping>forecast.shipping||forecast.anousithReturnFreight>forecast.returnFreight)return null
 const other=forecast.shipping-forecast.anousithShipping,returnFreight=forecast.returnFreight-forecast.anousithReturnFreight
 return {carrier:carrierFee,other,returnFreight,redispatch:0,total:carrierFee+other+returnFreight}
}
