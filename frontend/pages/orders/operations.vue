<script setup lang="ts">
definePageMeta({middleware:'auth'})
const {can}=useAuth(),{l}=useLocale()
if(!can('orders:read'))throw createError({statusCode:403})
type Link={path:string;icon:string;label:string;subtitle:string;allowed:boolean}
const t=(lo:string,th:string,en:string)=>l({lo,th,en})
const search=ref('')
const finance=()=>can('analytics:read')&&can('settings:update')
const groups=computed<{title:string;links:Link[]}[]>(()=>[
 {title:t('ພາບລວມ & ການຂາຍ','ภาพรวมและการขาย','Overview & sales'),links:[
  {path:'/orders/owner-overview',icon:'mdi-view-dashboard-outline',label:t('ພາບລວມຮ້ານ','ภาพรวมร้าน','Owner overview'),subtitle:t('ເງິນ, Stock ແລະຄິວວຽກ','เงิน สต็อก งานค้าง','Cash, stock, work queue'),allowed:finance()},
  {path:'/orders',icon:'mdi-clipboard-list-outline',label:'Orders',subtitle:t('ຈັດການອໍເດີ','จัดการออเดอร์','Fulfillment'),allowed:true},
  {path:'/pos',icon:'mdi-cash-register',label:'POS',subtitle:t('ຂາຍໜ້າຮ້ານ','ขายหน้าร้าน','Counter sales'),allowed:can('orders:create')},
  {path:'/live-chat',icon:'mdi-forum-outline',label:t('ກ່ອງຂໍ້ຄວາມ','กล่องข้อความ','Live chat'),subtitle:t('ຕອບແຊັດ ແລະຂຶ້ນອໍເດີ','ตอบแชทและสร้างออเดอร์','Reply and create orders'),allowed:can('pages:read')},
  {path:'/leads',icon:'mdi-account-group-outline',label:t('ລູກຄ້າທີ່ສົນໃຈ','ลูกค้าที่สนใจ','Leads'),subtitle:t('ຕິດຕາມການຂາຍ','ติดตามการขาย','Sales follow-up'),allowed:can('customers:read')},
  {path:'/orders/customers',icon:'mdi-account-group-outline',label:t('ລູກຄ້າ','ลูกค้า','Customers'),subtitle:t('ຊື້ຊ້ຳ ແລະປະຫວັດ','ซื้อซ้ำและประวัติ','Repeat & history'),allowed:can('customers:read')},
  {path:'/orders/customer-insights',icon:'mdi-account-heart-outline',label:t('ວິເຄາະລູກຄ້າ','วิเคราะห์ลูกค้า','Customer insights'),subtitle:t('ຊື້ຊ້ຳ ແລະສິນຄ້າຊື້ຄູ່ກັນ','ซื้อซ้ำและซื้อคู่กัน','Repeat and basket pairs'),allowed:finance()&&can('customers:read')},
  {path:'/orders/customer-history',icon:'mdi-account-search-outline',label:t('ຄົ້ນຫາປະຫວັດເບີໂທ','ค้นประวัติเบอร์โทร','Phone history'),subtitle:t('Order ແລະບິນຂົນສົ່ງ','ออเดอร์และบิลขนส่ง','Orders & carrier bills'),allowed:true}
 ]},
 {title:t('ສາງ & ຈັດຊື້','คลังและจัดซื้อ','Inventory & purchasing'),links:[
  {path:'/products',icon:'mdi-package-variant-closed',label:t('ສິນຄ້າ','สินค้า','Products'),subtitle:'SKU, price, cost',allowed:can('pages:read')},
  {path:'/warehouses',icon:'mdi-warehouse',label:t('ສາງ','คลัง','Warehouses'),subtitle:t('ຈຳນວນໃນສາງ','จำนวนในคลัง','Location stock'),allowed:can('pages:read')||can('orders:create')},
  {path:'/orders/stock-insights',icon:'mdi-chart-box-outline',label:t('ວິເຄາະ Stock','วิเคราะห์สต็อก','Stock insights'),subtitle:t('ທຶນຈົມ, ຈຳນວນແລະພະຍາກອນ','ทุนจม จำนวนและพยากรณ์','Value, availability and forecast'),allowed:finance()},
  {path:'/orders/stock-transfer',icon:'mdi-swap-horizontal',label:t('ໂອນ Stock','โอนสต็อก','Stock transfer'),subtitle:t('ລະຫວ່າງສາງ','ระหว่างคลัง','Between warehouses'),allowed:can('pages:connect')},
  {path:'/orders/procurement',icon:'mdi-cart-arrow-down',label:t('ຈັດຊື້ / Supplier','จัดซื้อ / Supplier','Purchasing / suppliers'),subtitle:t('ຮັບເຂົ້າ ແລະໜີ້ຄ້າງ','รับเข้าและเจ้าหนี้','Receiving and payables'),allowed:can('settings:update')}
 ]},
 {title:t('ຂົນສົ່ງ & ຮັບຄືນ','ขนส่งและรับคืน','Shipping & returns'),links:[
  {path:'/orders/carrier-inbox',icon:'mdi-package-variant',label:t('ບິນຂົນສົ່ງ','บิลขนส่ง','Carrier bills'),subtitle:t('Sync ບິນນອກລະບົບ','Sync บิลภายนอก','Sync external bills'),allowed:can('settings:update')},
  {path:'/orders/returns',icon:'mdi-backup-restore',label:t('ກວດຮັບສິນຄ້າຕີກັບ','ตรวจรับสินค้าตีกลับ','Return inspection'),subtitle:t('ຂອງດີ/ເສຍ/ຫາຍ','ดี/เสีย/หาย','Sellable / damaged / lost'),allowed:true},
  {path:'/orders/carrier-performance',icon:'mdi-truck-fast-outline',label:t('ຜົນຂົນສົ່ງ','ผลขนส่ง','Carrier performance'),subtitle:t('ຄ່າສົ່ງ ແລະຕີກັບ','ค่าส่งและตีกลับ','Freight & returns'),allowed:finance()},
  {path:'/settings/shipping',icon:'mdi-cog-outline',label:t('ຕັ້ງຄ່າຂົນສົ່ງ','ตั้งค่าขนส่ง','Shipping settings'),subtitle:t('ເຊື່ອມຂົນສົ່ງ','เชื่อมขนส่ง','Carrier connections'),allowed:can('settings:update')}
 ]},
 {title:t('ການເງິນ & ລາຍງານ','การเงินและรายงาน','Finance & reports'),links:[
  {path:'/orders/finance',icon:'mdi-wallet-outline',label:t('Cash Flow','Cash Flow','Cash flow'),subtitle:t('ຮັບ-ຈ່າຍ ແລະປິດຍອດ','รับจ่ายและปิดยอด','Receipts, expenses, close'),allowed:finance()},
  {path:'/orders/cod-remittances',icon:'mdi-cash-check',label:t('ກວດຮັບເງິນ COD','กระทบยอด COD','COD reconciliation'),subtitle:t('ກວດເງິນໂອນແທ້','ตรวจยอดโอนจริง','Bank receipt evidence'),allowed:finance()},
  {path:'/orders/profit-statement',icon:'mdi-file-chart-outline',label:t('ລາຍງານກຳໄລ','รายงานกำไร','Profit statement'),subtitle:t('ຍອດຂາຍ, ທຶນ, ຄ່າໃຊ້ຈ່າຍ','ยอดขาย ทุน ค่าใช้จ่าย','Sales, costs and expenses'),allowed:finance()},
  {path:'/orders/ad-profit',icon:'mdi-chart-line',label:t('ກຳໄລ Ads','กำไร Ads','Ad contribution'),subtitle:t('Account, Campaign, Product','Account, Campaign, Product','Account, campaign, product'),allowed:finance()},
  {path:'/orders/staff-performance',icon:'mdi-account-clock-outline',label:t('ຜົນງານທີມ & Audit','ผลงานทีมและ Audit','Staff & audit'),subtitle:t('ຄ່າຄອມ ແລະປະຫວັດ','คอมและประวัติ','Commission and history'),allowed:can('analytics:read')&&can('users:read')}
 ]},
 {title:t('ຊ່ອງທາງ & ຕັ້ງຄ່າ','ช่องทางและตั้งค่า','Channels & settings'),links:[
  {path:'/meta-pages',icon:'mdi-web',label:t('ຊ່ອງທາງການຂາຍ','ช่องทางการขาย','Sales channels'),subtitle:'Facebook · WhatsApp',allowed:can('pages:read')},
  {path:'/replies',icon:'mdi-message-text-outline',label:t('ຊຸດຂໍ້ຄວາມ','ชุดข้อความ','Reply sets'),subtitle:t('ຂໍ້ຄວາມທີ່ໃຊ້ຄືນ','ข้อความใช้ซ้ำ','Reusable replies'),allowed:can('pages:read')},
  {path:'/auto-replies',icon:'mdi-lightning-bolt-outline',label:t('ຕອບອັດຕະໂນມັດ','ตอบอัตโนมัติ','Automated replies'),subtitle:t('ກົດການຕອບ','กฎการตอบ','Reply rules'),allowed:can('pages:read')},
  {path:'/settings',icon:'mdi-cog-outline',label:t('ຕັ້ງຄ່າ','ตั้งค่า','Settings'),subtitle:t('ບັນຊີ, ທີມ, ແຈ້ງເຕືອນ','บัญชี ทีม แจ้งเตือน','Account, team, notifications'),allowed:true}
 ]}
].map(g=>({...g,links:g.links.filter(x=>x.allowed&&(!search.value.trim()||[g.title,x.label,x.subtitle].join(" ").toLowerCase().includes(search.value.trim().toLowerCase())))})).filter(g=>g.links.length))
</script>
<template>
 <section class="workbench"><AppPageHeader :title="t('ສູນຈັດການຮ້ານ','ศูนย์จัดการร้าน','Work center')"><v-btn variant="text" prepend-icon="mdi-arrow-left" to="/">{{t('ພາບລວມ','ภาพรวม','Overview')}}</v-btn></AppPageHeader>
 <AppListControls v-model:search="search" :search-label="t('ຄົ້ນຫາວຽກ ຫຼືໜ້າຈັດການ','ค้นหางานหรือหน้าจัดการ','Find a task or page')"/>
 <p v-if="!groups.length" role="status">{{t('ບໍ່ພົບວຽກທີ່ຄົ້ນຫາ','ไม่พบงานที่ค้นหา','No matching tasks')}} <button class="clear-task" @click="search=''">{{t('ລ້າງ','ล้าง','Clear')}}</button></p>
 <div class="groups"><section v-for="group in groups" :key="group.title" class="group"><h2>{{group.title}}</h2><NuxtLink v-for="item in group.links" :key="item.path" :to="item.path" class="item"><v-icon :icon="item.icon" size="22"/><span><strong>{{item.label}}</strong><small>{{item.subtitle}}</small></span><v-icon icon="mdi-chevron-right" size="18"/></NuxtLink></section></div>

 </section>
</template>
<style scoped>
.workbench{display:grid;gap:16px;max-width:1100px;margin:auto;padding-bottom:24px}.groups{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px;align-items:start}.group{background:white;border:1px solid #dce2ea;border-radius:12px;padding:16px;min-width:0}.group h2{font-size:17px;margin:0 0 8px}.item{display:flex;align-items:center;min-height:58px;gap:12px;border-bottom:1px solid #e4e8ed;text-decoration:none;color:#23334a;padding:10px 0}.item:last-child{border-bottom:0}.item:focus-visible{outline:2px solid #0064e0;outline-offset:3px}.item:hover{color:#0064e0}.item>span{flex:1;min-width:0;display:grid;gap:3px}.item strong{font-size:14px}.item small{font-size:12px;color:#5c6878;line-height:1.5}.item>i:last-child{color:#748194}@media(max-width:700px){.groups{grid-template-columns:1fr;gap:12px}.group{padding:12px}}
.workbench :deep(.packdee-page-header){margin-bottom:0}.workbench :deep(.packdee-list-controls){margin:0}.summary-expander{padding:12px;background:var(--color-surface);border:1px solid var(--color-border-subtle);border-radius:12px}.summary-expander summary{min-height:44px;cursor:pointer;padding:10px 0;font-weight:600}.clear-task{color:var(--color-primary);background:none;border:0;min-height:44px;cursor:pointer}
</style>
