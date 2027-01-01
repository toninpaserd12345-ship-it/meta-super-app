import type { Order } from '~/types/automation'

export type CancellationBlock = 'terminal' | 'handoff' | 'carrier' | 'cod' | 'permission'
export function cancellationBlock(order: Order | undefined, allowed: boolean): CancellationBlock | undefined {
  if (!allowed || !order) return 'permission'
  if (order.dispatchHandoffAt || order.carrierOriginReceivedAt || ['shipping','delivered','returned'].includes(order.fulfillmentStatus)) return 'handoff'
  if (!['pending','confirmed'].includes(order.fulfillmentStatus)) return 'terminal'
  if (order.carrierSyncState || order.carrierSubmittedAt || order.carrierParcelId || order.deliveryTracking) return 'carrier'
  if (Number(order.codMerchantAdvanceLak || 0)>0 || Number(order.codRecordedGrossLak || 0)>0 || Number(order.codRecordedNetLak || 0)>0) return 'cod'
  return undefined
}
