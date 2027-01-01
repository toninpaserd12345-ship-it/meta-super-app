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
