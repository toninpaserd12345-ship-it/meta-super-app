<script setup lang="ts">
import type {PublicProductDetails} from '~/types/product-share'
definePageMeta({layout:false})
useHead({title:'ຂໍ້ມູນສິນຄ້າ | Packdee',meta:[{name:'referrer',content:'no-referrer'},{name:'robots',content:'noindex,nofollow'}]})
const item=shallowRef<PublicProductDetails>()
const pending=ref(true)
const unavailable=ref(false)
let generation=0
async function load(){
  const seq=++generation
  item.value=undefined;pending.value=true;unavailable.value=false
  const token=location.hash.slice(1)
  if(!/^[a-f0-9]{64}$/.test(token)){unavailable.value=true;pending.value=false;return}
  try {
    const result=await $fetch<PublicProductDetails>('/api/product-share/view',{method:'POST',body:{token},retry:0})
    if(seq===generation)item.value=result
  }catch(e){if(seq===generation)unavailable.value=(e as {statusCode?:number}).statusCode===404}
  finally{if(seq===generation)pending.value=false}
}
onMounted(()=>{void load();window.addEventListener('hashchange',load)})
onBeforeUnmount(()=>{generation++;window.removeEventListener('hashchange',load)})
</script>
<template>
  <main class="customer-product">
    <header><strong>Packdee</strong><span>ຂໍ້ມູນສິນຄ້າ</span></header>
    <div v-if="pending" class="public-state" role="status">ກຳລັງໂຫຼດ…</div>
    <template v-else-if="item">
      <ProductShareCard :details="item"/>
      <p class="customer-note">ສອບຖາມລາຄາປັດຈຸບັນ ແລະສິນຄ້າທີ່ຍັງມີ ຜ່ານແຊັດຂອງຮ້ານ.</p>
    </template>
    <div v-else class="public-state" role="status">
      <h1>{{unavailable?'Link ນີ້ບໍ່ເປີດໃຊ້ແລ້ວ':'ໂຫຼດບໍ່ສຳເລັດ'}}</h1>
      <p>{{unavailable?'ກະລຸນາຂໍ Link ໃໝ່ຈາກຮ້ານ.':'ກວດກາ Internet ແລ້ວລອງໃໝ່.'}}</p>
      <button v-if="!unavailable" @click="load">ລອງໃໝ່</button>
    </div>
  </main>
</template>
<style scoped>
.customer-product{width:100%;max-width:510px;margin:auto;padding:16px;min-height:100dvh;box-sizing:border-box;color:#18243a}
header{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:8px 0 20px;font-size:14px;color:#53647b}
header strong{font-size:22px;font-weight:750;color:#1858a6}
.customer-note{margin:16px 2px;font-size:14px;line-height:1.7;color:#53647b}
.public-state{border:1px solid #e1e7ee;border-radius:14px;padding:20px;background:#fff;line-height:1.7}
.public-state h1{font-size:18px;margin-bottom:10px}
button{min-height:44px;padding:10px 16px;background:#1858a6;color:white;border-radius:10px;margin-top:12px}
</style>
