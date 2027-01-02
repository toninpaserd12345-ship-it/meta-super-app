<script setup lang="ts">
import {formatBusinessDateTime} from '~/utils/business-time'
type Group={minute:string;count:number;kip:number|null;thb:number|null;usd:number|null}
const props=defineProps<{evidence:{groups:Group[]|null;unknownTime:number;covered:number;total:number;complete:boolean}}>()
const {l}=useLocale()
const tr=(lo:string,th:string,en:string)=>l({lo,th,en})
const money=(n:number|null,c:string)=>n==null?'—':n.toLocaleString('en-US',{maximumFractionDigits:c==='LAK'?0:2})+' '+c
</script>
<template>
 <details v-if="evidence.groups===null||evidence.groups.length||evidence.unknownTime" class="transfer-groups" data-testid="cod-transfer-minutes">
  <summary>{{tr('ກວດຍອດຕາມເວລາໂອນ','ตรวจยอดตามเวลาโอน','Compare totals by reported transfer time')}}</summary>
  <small>{{tr('ກຸ່ມບິນໃນນາທີດຽວກັນ (ICT) · ບໍ່ແມ່ນຢືນຢັນລາຍການໂອນທະນາຄານ','กลุ่มบิลในนาทีเดียวกัน (ICT) · ไม่ใช่การยืนยันธุรกรรมธนาคาร','Statements in the same minute (ICT) · not verified bank transactions')}}</small>
  <small v-if="!evidence.complete">{{tr('ສະເພາະຂໍ້ມູນທີ່ດຶງໄດ້','เฉพาะข้อมูลที่ดึงได้','Loaded statements only')}} · {{evidence.covered}} / {{evidence.total}}</small>
  <small v-if="evidence.groups===null">{{tr('ລາຍການຊ້ຳ · ກວດຍອດຄືນ','รายการซ้ำ · ตรวจยอดอีกครั้ง','Duplicate evidence · totals withheld')}}</small>
  <div v-for="g in evidence.groups||[]" :key="g.minute" class="transfer-group">
   <div><strong>{{formatBusinessDateTime(g.minute)}}</strong><small>{{g.count}} {{tr('ບິນ','บิล','statements')}}</small></div>
   <div class="transfer-values"><strong>{{money(g.kip,'LAK')}}</strong><small v-if="g.thb===null||g.thb!==0">{{money(g.thb,'THB')}}</small><small v-if="g.usd===null||g.usd!==0">{{money(g.usd,'USD')}}</small></div>
  </div>
  <small v-if="evidence.unknownTime">{{tr('ຂາດເວລາໂອນ','ขาดเวลาโอน','Transfer time unknown')}} · {{evidence.unknownTime}}</small>
 </details>
</template>
<style scoped>
.transfer-groups{border:1px solid rgba(var(--v-border-color),.16);border-radius:10px;padding:10px;display:grid;gap:8px}.transfer-groups summary{min-height:32px;cursor:pointer;font-weight:600}.transfer-groups small{display:block;font-size:12px;line-height:1.5}.transfer-group{display:flex;justify-content:space-between;gap:10px;padding:9px 0;border-bottom:1px solid rgba(var(--v-border-color),.12)}.transfer-group:last-of-type{border-bottom:0}.transfer-values{text-align:right;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}
</style>
