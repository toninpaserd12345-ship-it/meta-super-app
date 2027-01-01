interface HistoryCursor {scanId:string;offset:number;restart:boolean}
interface HistoryProgress {scanId:string;offset:number;total:number;state:string}
// Retry a failed step only on explicit user action using a fresh GET cursor.
// Reject a stalled, backwards or unexpectedly rotated running scan.
export function nextHistoryStep(previous:HistoryCursor,current:HistoryProgress):HistoryCursor{
 if(current.state!=='running'||!current.scanId||!Number.isInteger(current.offset)||!Number.isInteger(current.total)||current.offset<1||current.offset>=current.total||current.total>20000)throw Error('Invalid scan progress')
 if(previous.scanId&&!previous.restart&&current.scanId!==previous.scanId)throw Error('Scan changed')
 if(!previous.restart&&current.offset<=previous.offset)throw Error('No scan progress')
 return {scanId:current.scanId,offset:current.offset,restart:false}
}

// Accept the actual observed official bill-share URL or an exact tracking
// number. Never visit or resolve arbitrary links entered in the picker.
export function selectedCarrierTracking(input:string):string {
 const value=input.trim()
 if (/^\d{8,30}$/.test(value)) return value
 try {
  const u=new URL(value)
  if(u.origin!=='https://app.anousith.express'||u.pathname!=='/landing/search_tracking/bill_share'||u.username||u.password||u.searchParams.getAll('tacking_number').length!==1)return ''
  const tracking=u.searchParams.get('tacking_number')||''
  return /^\d{8,30}$/.test(tracking)?tracking:''
 }catch{return ''}
}
