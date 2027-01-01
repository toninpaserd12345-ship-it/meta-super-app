<script setup lang="ts">
import type {Order} from '~/types/automation'
import {packingPaymentEvidence} from '~/utils/order-receipt-evidence'
import {supportsAutomaticShipping} from '~/utils/shipping-providers'
const {l}=useLocale()
const {can}=useAuth()
const canViewShopCosts=computed(()=>can("analytics:read")&&can("settings:update"))
const props=defineProps<{order:Order}>()
const facts=computed(()=>packingPaymentEvidence(props.order,supportsAutomaticShipping(props.order.deliveryCourier)))
const formatMoney=(amount:number,currency:string)=>new Intl.NumberFormat().format(amount)+' '+currency
const paymentLabel=(state:string)=>state==='paid'?l({lo:'ຈ່າຍສິນຄ້າແລ້ວ',th:'ชำระค่าสินค้าแล้ว',en:'Items paid'}):state==='cod'?l({lo:'COD ເກັບປາຍທາງ',th:'COD เก็บปลายทาง',en:'COD due'}):state==='cod_review'?l({lo:'ກວດສະຖານະ COD',th:'ตรวจสถานะ COD',en:'Verify COD status'}):state==='refunded'?l({lo:'ຄືນເງິນ',th:'คืนเงิน',en:'Refunded'}):l({lo:'ລໍຊຳລະ',th:'รอชำระ',en:'Payment due'})
const feeLabel=(mode:string)=>mode==='shop'?l({lo:'ຮ້ານຮັບຄ່າຝາກ',th:'ร้านรับผิดชอบค่าส่ง',en:'Shop covers freight'}):mode==='recipient'?l({lo:'ລູກຄ້າເສຍຄ່າຝາກປາຍທາງ',th:'ลูกค้าจ่ายค่าส่งปลายทาง',en:'Recipient pays freight'}):mode==='pickup'?l({lo:'ຮັບເອງ · ບໍ່ມີຄ່າຝາກ',th:'รับเอง · ไม่มีค่าฝาก',en:'Pickup · no carrier fee'}):l({lo:'ກວດຜູ້ຈ່າຍຄ່າຝາກ',th:'ตรวจผู้จ่ายค่าส่ง',en:'Verify freight payer'})
</script>
<template>
<div class="packing-payment" data-testid="packing-payment-cue">
          <div class="packing-payment-top"><span class="packing-payment-badge" :data-state="facts.payment"><v-icon :icon="facts.payment==='paid'?'mdi-check-circle-outline':facts.payment==='cod'?'mdi-cash-multiple':facts.payment==='refunded'?'mdi-cash-refund':'mdi-clock-outline'" size="16"/>{{paymentLabel(facts.payment)}}</span><strong>{{order.isCod?(facts.cod!==null?formatMoney(facts.cod!,order.currency):'—'):formatMoney(order.totalAmount,order.currency)}}</strong></div>
          <div v-if="order.isCod&&facts.cod===null" class="packing-fee-row" data-tone="unknown"><v-icon icon="mdi-alert-circle-outline" size="16"/>{{l({lo:'ກວດຍອດ COD',th:'ตรวจยอด COD',en:'Verify COD amount'})}}</div>
          <div class="packing-fee-row" :data-tone="facts.freightMode"><v-icon :icon="facts.freightMode==='unknown'?'mdi-alert-circle-outline':facts.freightMode==='pickup'?'mdi-storefront-outline':facts.freightMode==='shop'?'mdi-store-outline':'mdi-truck-outline'" size="16"/><span>{{feeLabel(facts.freightMode)}}</span><b v-if="facts.freightMode==='recipient'&&facts.carrierQuote!==null">{{formatMoney(facts.carrierQuote!,'LAK')}}</b></div>
          <div v-if="order.isCod&&(facts.prepaid??0)>0" class="packing-fee-row"><span>{{l({lo:'ຈ່າຍລ່ວງໜ້າ',th:'จ่ายล่วงหน้า',en:'Prepaid'})}}</span><b>{{formatMoney(facts.prepaid!,order.currency)}}</b></div>
          <div v-if="facts.includesOrderShipping" class="packing-fee-row"><span>{{l({lo:'ຄ່າສົ່ງຮວມໃນ COD',th:'ค่าส่งรวมใน COD',en:'Order freight in COD'})}}</span><b>{{formatMoney(facts.orderFreight!,order.currency)}}</b></div>
          <div v-if="order.isCod&&facts.freightMode==='shop'" class="packing-fee-row"><span>{{facts.actualDeductions===null?l({lo:'ຍອດຫັກ COD ລໍກວດ',th:'รอตรวจยอดหัก COD',en:'COD deductions pending verification'}):canViewShopCosts?l({lo:'ຫັກ COD ລວມ',th:'หัก COD รวม',en:'Total COD deductions'}):l({lo:'ບັນທຶກຍອດຫັກ COD ແລ້ວ',th:'บันทึกยอดหัก COD แล้ว',en:'COD deductions recorded'})}}</span><b v-if="canViewShopCosts&&facts.actualDeductions!==null">{{formatMoney(facts.actualDeductions!,'LAK')}}</b></div>
          <div v-if="facts.amountAtDestinationEstimate!==null" class="packing-due-row"><span>{{l({lo:'ຈ່າຍປາຍທາງ (ປະມານ)',th:'จ่ายปลายทาง (ประมาณ)',en:'Est. due at destination'})}}</span><strong>{{formatMoney(facts.amountAtDestinationEstimate!,'LAK')}}</strong></div>
        </div>
</template>
<style scoped>
.packing-payment{display:grid;gap:5px;text-align:left;border:1px solid var(--color-border-subtle);border-radius:8px;padding:8px;min-width:0}
.packing-payment-top,.packing-fee-row,.packing-due-row{display:flex;align-items:center;gap:6px;justify-content:space-between;flex-wrap:wrap;min-width:0}
.packing-payment-top>strong,.packing-due-row>strong{font-size:14px;line-height:1.4;white-space:nowrap;font-variant-numeric:tabular-nums}
.packing-payment-badge{display:inline-flex;align-items:center;gap:4px;min-width:0;padding:3px 6px;border-radius:6px;font-size:12px;font-weight:700;background:var(--color-surface-soft);color:var(--color-text-secondary)}
.packing-payment-badge[data-state=paid]{background:#e6f6ed;color:#16643c}.packing-payment-badge[data-state=cod]{background:#fff1df;color:#93500c}.packing-payment-badge[data-state=refunded]{background:var(--color-error-soft);color:var(--color-error)}.packing-payment-badge:is([data-state=unpaid],[data-state=cod_review]){background:#f5f0db;color:#765600}
.packing-fee-row{font-size:12px;line-height:1.5;font-weight:500;color:var(--color-text-secondary)}.packing-fee-row>span{flex:1 1 auto;min-width:0}.packing-fee-row>.v-icon{flex:none}.packing-fee-row[data-tone=unknown]{color:#8a600b;background:#fff8e0;padding:4px 6px;border-radius:6px}.packing-fee-row[data-tone=recipient]{color:#824b13}.packing-fee-row[data-tone=shop],.packing-fee-row[data-tone=pickup]{color:#17663b}.packing-fee-row>b{font-weight:650;white-space:nowrap}
.packing-due-row{padding-top:5px;border-top:1px solid var(--color-border-subtle);font-size:12px;color:var(--color-text)}
@media(max-width:900px){.packing-payment{gap:5px;padding:8px 10px}.packing-payment-top{flex-wrap:nowrap}}
</style>
