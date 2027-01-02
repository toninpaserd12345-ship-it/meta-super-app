// Commerce's backend closes the sales day in ICT (+07:00). Render the same
// date in SSR, on a Lao phone, and on a device set to another timezone.
export const BUSINESS_TIME_ZONE = 'Asia/Vientiane'
const formatter = new Intl.DateTimeFormat('en-GB', {
  timeZone: BUSINESS_TIME_ZONE, calendar: 'gregory', numberingSystem: 'latn',
  year: 'numeric', month: '2-digit', day: '2-digit',
  hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
})
type DateInput = string | number | Date | null | undefined
function dateParts(value: DateInput) {
  if(value == null || value === '') return null
  if(typeof value === 'string' && !/^\d{4}-\d{2}-\d{2}$/.test(value) && !/(?:Z|[+-]\d{2}:?\d{2})$/i.test(value)) return null
  const instant=new Date(value)
  if(!Number.isFinite(instant.getTime()))return null
  if(typeof value==='string' && /^\d{4}-\d{2}-\d{2}$/.test(value) && instant.toISOString().slice(0,10)!==value)return null
  const parts=Object.fromEntries(formatter.formatToParts(instant).map(x=>[x.type,x.value]))
  return {year:parts.year,month:parts.month,day:parts.day,hour:parts.hour,minute:parts.minute}
}
export function formatBusinessDate(value:DateInput):string {
  const p=dateParts(value)
  return p ? `${p.day}/${p.month}/${p.year}` : '—'
}
export function formatBusinessTime(value:DateInput):string {
  const p=dateParts(value)
  return p ? `${p.hour}:${p.minute}` : '—'
}
export function formatBusinessDateTime(value:DateInput):string {
  const p=dateParts(value)
  return p ? `${p.day}/${p.month}/${p.year}, ${p.hour}:${p.minute}` : '—'
}
export function businessDateKey(value:DateInput=Date.now()):string {
  const p=dateParts(value)
  return p ? `${p.year}-${p.month}-${p.day}` : ''
}

// Report filter URLs contain only validated ICT calendar dates, never records.
export function reportDateParam(value:unknown,fallback:string,today:string):string {
  return typeof value==='string'&&/^\d{4}-\d{2}-\d{2}$/.test(value)&&value<=today&&businessDateKey(value)===value?value:fallback
}
export function reportDateRange(query:{from?:unknown;through?:unknown},today:string,defaultFrom=today.slice(0,8)+'01'){
  const through=reportDateParam(query.through,today,today)
  const from=reportDateParam(query.from,defaultFrom,today)
  return {from:from>through?through:from,through}
}

export type DashboardPreset='today'|'week'|'month'|'custom'
export function dashboardPreset(query:{from?:unknown;through?:unknown;preset?:unknown},today:string):DashboardPreset{
 const range=reportDateRange(query,today)
 if(range.through!==today)return 'custom'
 const week=new Date(today+'T00:00:00Z');week.setUTCDate(week.getUTCDate()-6)
 const matches:DashboardPreset[]=[]
 if(range.from===today)matches.push('today')
 if(range.from===week.toISOString().slice(0,10))matches.push('week')
 if(range.from===today.slice(0,8)+'01')matches.push('month')
 if(query.preset==='custom')return 'custom'
 if(matches.includes(query.preset as DashboardPreset))return query.preset as DashboardPreset
 return matches.includes('month')?'month':matches[0]||'custom'
}

export function completedMonthPeriod(month:unknown,today:string){
 if(typeof month!=='string'||!/^\d{4}-(0[1-9]|1[0-2])$/.test(month)||month>=today.slice(0,7))return null
 const from=month+'-01'
 if(businessDateKey(from)!==from)return null
 const end=new Date(from+'T00:00:00Z');end.setUTCMonth(end.getUTCMonth()+1);end.setUTCDate(0)
 return {from,through:end.toISOString().slice(0,10)}
}
export function previousBusinessMonth(today:string){
 const day=new Date(today.slice(0,7)+'-01T00:00:00Z');day.setUTCDate(0);return day.toISOString().slice(0,7)
}
export function cashPeriodContains(key:string,date:string){return key.length===7?date.startsWith(key+'-'):key===date}
