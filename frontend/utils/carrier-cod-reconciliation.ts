// Carrier-account collected and statement-created totals have different date
// bases. This is a reference comparison, never a bank transaction or revenue.
type Currency = 'LAK'|'THB'|'USD'
type Group = { count:number;kip:number|null;thb:number|null;usd:number|null }
type Summary = { total:number;covered:number;complete:boolean;unknown:number;unconfirmed:Group;awaitingTransfer:Group;transferred:Group }
type Report = {collectedKip:number|null;collectedThb:number|null;collectedUsd:number|null}
export function compareCarrierCOD(report:Report,cod:Summary|null|undefined) {
 if(!cod||!cod.complete||cod.unknown!==0||!Number.isSafeInteger(cod.total)||cod.total<0||cod.covered!==cod.total)return []
 const groups=[cod.unconfirmed,cod.awaitingTransfer,cod.transferred]
 if(groups.some(g=>!Number.isSafeInteger(g.count)||g.count<0)||groups.reduce((sum,g)=>sum+g.count,0)!==cod.total)return []
 const result:{currency:Currency;accountCollected:number|null;statementTotal:number|null;difference:number|null}[]=[]
 for(const [currency,gKey,rKey,scale] of [['LAK','kip','collectedKip',1],['THB','thb','collectedThb',100],['USD','usd','collectedUsd',100]] as const){
  const minor=(v:number|null):bigint|null=>{
   if(v==null||!Number.isFinite(v)||v<0)return null
   const raw=v*scale,n=Math.round(raw)
   if(!Number.isSafeInteger(n)||Math.abs(raw-n)>0.000001)return null
   return BigInt(n)
  }
  const reported=minor(report[rKey])
  const values=groups.map(g=>minor(g[gKey]))
  const sum=values.some(v=>v===null)?null:values.reduce<bigint>((a,b)=>a+(b??0n),0n)
  if(sum!==null&&sum>BigInt(Number.MAX_SAFE_INTEGER))continue
  if(currency!=='LAK'&&reported===0n&&sum===0n)continue
  result.push({currency,accountCollected:reported===null?null:Number(reported)/scale,statementTotal:sum===null?null:Number(sum)/scale,difference:reported===null||sum===null?null:Number(sum-reported)/scale})
 }
 return result
}
