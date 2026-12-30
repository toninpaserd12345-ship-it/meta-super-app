// One capability entry per verified provider; unsupported couriers remain manual.
// Provider-specific field requirements belong to their own components and Go adapters.
export type ShippingForm = 'anousith'
const forms: Readonly<Record<string, ShippingForm>> = Object.freeze({
  'Anousith Express': 'anousith',
})
export function shippingForm(courier: string | undefined | null): ShippingForm | undefined {
  const key=courier?.trim() || 'Anousith Express'
  return Object.hasOwn(forms,key)?forms[key]:undefined
}
export function supportsAutomaticShipping(courier: string | undefined | null): boolean {
  return shippingForm(courier) !== undefined
}
