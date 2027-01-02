// Financial comparison uses one absolute scale per chart. Unknown values
// are not zero; the caller renders a dash and omits the corresponding bar.
export function financeChartMax(rows: {value?:number|null}[]):number {
  return Math.max(1,...rows.map(({value})=>typeof value==='number'&&Number.isFinite(value)?Math.abs(value):0))
}
export function financeBarWidth(value:unknown,max:number):string {
  return typeof value==='number'&&Number.isFinite(value)&&Number.isFinite(max)&&max>0
    ? Math.min(100,Math.abs(value)/max*100)+'%' : '0%'
}
