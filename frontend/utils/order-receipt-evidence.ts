import type { Order } from '../types/automation'

function money(value?: number | null): number | null {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0 ? value : null
}
// Accounting costs, carrier quotes and order totals have different meanings.
// Only a saved carrier fee-payer choice permits an estimated doorstep amount.
export function orderReceiptEvidence(order: Order, automaticCarrier: boolean) {
  const cod = order.isCod === true ? money(order.codAmount) : null
  const prepaid = money(order.prepaidAmount)
  const carrierQuote = automaticCarrier ? money(order.carrierReferencePrice) : null
  const carrierPayer = automaticCarrier && typeof order.shipmentDraft?.feePaid === 'boolean'
    ? order.shipmentDraft.feePaid ? 'shop' : 'recipient'
    : null
  const settled = order.codTransferStatus === 'settled' || order.codTransferStatus === 'transferred'
  const active = ['pending', 'confirmed', 'shipping'].includes(order.fulfillmentStatus) && order.paymentStatus !== 'refunded'
  const codAgrees = order.isCod === true
    ? order.shipmentDraft?.cod === true && cod !== null && cod > 0 && cod === money(order.shipmentDraft.codAmount) && !settled && order.paymentStatus === 'unpaid'
    : order.shipmentDraft?.cod === false && order.paymentStatus === 'paid'
  // The carrier's fee quote is LAK, unlike the merchant freight/accounting cost.
  const amountAtDestinationEstimate = automaticCarrier && order.currency === 'LAK' && active && carrierPayer && codAgrees
    ? carrierPayer === 'shop' ? (cod ?? 0) : carrierQuote === null ? null : (cod ?? 0) + carrierQuote
    : null
  return {
    cod, prepaid, carrierQuote, carrierPayer, amountAtDestinationEstimate, settled,
    actualFreight: money(order.actualShipping),
    fees: money(order.fees),
    returnFee: order.returnFee && order.returnFee > 0 ? money(order.returnFee) : null,
    recordedCODGross: order.isCod ? money(order.codRecordedGrossLak) : null,
    recordedCODNet: order.isCod ? money(order.codRecordedNetLak) : null,
    trackingVerified: automaticCarrier && order.carrierSyncState === 'synced' && typeof order.deliveryTracking === 'string' && /^\d{8,30}$/.test(order.deliveryTracking),
  }
}

/** Packing cues are evidence-based, not a substitute for a COD remittance. */
export function packingPaymentEvidence(order: Order, automaticCarrier: boolean) {
  const e=orderReceiptEvidence(order,automaticCarrier)
  const total=money(order.totalAmount), orderFreight=money(order.shippingFee)
  const isCod=order.isCod===true
  const payment=order.paymentStatus==='refunded'?'refunded':order.paymentStatus==='paid'?'paid':isCod?e.settled?'cod_review':'cod':'unpaid'
  const freightMode=order.deliveryCourier==='Store Pickup'?'pickup':e.carrierPayer??'unknown'
  const includesOrderShipping=isCod&&e.cod!==null&&total!==null&&e.cod===total&&(e.prepaid===null||e.prepaid===0)&&orderFreight!==null&&orderFreight>0
  // An actual gross/net remittance gives total deductions, never the freight-only amount.
  const actualDeductions=e.recordedCODGross!==null&&e.recordedCODNet!==null&&e.recordedCODGross>=e.recordedCODNet
    ?e.recordedCODGross-e.recordedCODNet:null
  return {...e,payment,freightMode,orderFreight,includesOrderShipping,actualDeductions}
}

// A plain sale needs one total, while a discount/freight adjustment needs a breakdown.
export function receiptShowSubtotal(order: Pick<Order,'subtotal'|'totalAmount'|'shippingFee'|'discount'>) {
  return order.subtotal!==order.totalAmount || !!order.shippingFee || !!order.discount
}
export function receiptMethodLabel(method?: string) {
  switch (method?.trim().toLowerCase()) {
    case 'cash': return {lo:'ເງິນສົດ',th:'เงินสด',en:'Cash'}
    case 'transfer': case 'bank transfer': return {lo:'ໂອນທະນາຄານ',th:'โอนธนาคาร',en:'Bank transfer'}
    case 'cod': return {lo:'ເກັບເງິນປາຍທາງ',th:'เก็บเงินปลายทาง',en:'Cash on delivery'}
    case 'promptpay': return {lo:'PromptPay',th:'PromptPay',en:'PromptPay'}
    case 'other': return {lo:'ອື່ນໆ',th:'อื่น ๆ',en:'Other'}
    default: return {lo:'ບໍ່ລະບຸວິທີຊຳລະ',th:'ไม่ระบุวิธีชำระ',en:'Method unspecified'}
  }
}
export function receiptCashTender(order: Pick<Order,'paymentMethod'|'paymentStatus'|'cashReceived'|'changeAmount'>) {
  if (order.paymentStatus!=='paid' || order.paymentMethod?.trim().toLowerCase()!=='cash') return null
  const received=money(order.cashReceived), change=money(order.changeAmount)
  return received===null ? null : {received,change}
}
