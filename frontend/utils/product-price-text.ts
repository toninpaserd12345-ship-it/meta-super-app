// Group plain numeric price labels without changing stored prices, currency,
// decimal digits, promotion phrases or template text.
export function formatPlainProductPrice(value: string): string {
 const match=/^([0-9]+)(\.[0-9]+)?(\s+(?:LAK|THB|USD))?$/.exec(value.trim())
 if(!match)return value
 return match[1]!.replace(/\B(?=(\d{3})+(?!\d))/g,',')+(match[2]||'')+(match[3]||'')
}
