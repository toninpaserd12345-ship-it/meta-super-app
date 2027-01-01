// One capability entry per verified provider; unsupported couriers remain manual.
// Provider-specific field requirements belong to their own components and Go adapters.
export type ShippingForm = 'anousith'
const forms: Readonly<Record<string, ShippingForm>> = Object.freeze({
  'Anousith Express': 'anousith',
})
export function shippingForm(courier: string | undefined | null): ShippingForm | undefined {
  const key=courier?.trim() || ''
  return Object.hasOwn(forms,key)?forms[key]:undefined
}
export function supportsAutomaticShipping(courier: string | undefined | null): boolean {
  return shippingForm(courier) !== undefined
}

export const shippingChoices = [
  { value: 'Anousith Express', label: 'Anousith Express (ອານຸສິດ)' },
  { value: 'HAL Logistics', label: 'HAL Logistics (ຮຸ່ງອາລຸນ)' },
  { value: 'Houngaloun', label: 'Houngaloun (ຮຸ່ງອາລຸນ)' },
  { value: 'Flash Express', label: 'Flash Express' },
  { value: 'Kerry Express', label: 'Kerry Express' },
  { value: 'J&T Express', label: 'J&T Express' },
  { value: 'Lao Post', label: 'ໄປສະນີລາວ (Lao Post)' },
  { value: 'Own Delivery', label: 'ຮ້ານສົ່ງເອງ / Own delivery' },
  { value: 'Store Pickup', label: 'ຮັບເອງທີ່ຮ້ານ (Store Pickup)' },
  { value: 'Other', label: 'ອື່ນໆ (Other)' },
]
