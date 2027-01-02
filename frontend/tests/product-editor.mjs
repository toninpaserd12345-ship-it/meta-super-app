import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
import {ref, reactive, computed} from 'vue'
const source=readFileSync(new URL('../pages/products/index.vue',import.meta.url),'utf8')
const piece=(a,b)=>source.slice(source.indexOf(a),source.indexOf(b,source.indexOf(a)))
const form=reactive({id:'',code:'TEST',salePrice:0,price:'',colors:'black, black, white',sizes:'',quantity:0,variants:''})
const variantsList=ref([{id:'existing',color:'black',size:'-',quantity:4,price:500,sku:'TEST-B'}])
const variantStructureLocked=ref(false)
const existingVariantKeys=ref(['["black",""]','["white",""]'])
const skuKey=v=>JSON.stringify([v.color==='-'?'':v.color,v.size==='-'?'':v.size])
const variantRowLocked=v=>existingVariantKeys.value.includes(skuKey(v))&&Number(v.quantity??0)>0
const canAppendVariant=computed(()=>!variantStructureLocked.value||existingVariantKeys.value.length>0)
const scope={form,variantsList,variantStructureLocked,computed,variantRowLocked,canAppendVariant}
const code=ts.transpile(piece('const optionalNumber','const deleteDialog')+piece('function generateVariants','function parseProductVariants'),{target:ts.ScriptTarget.ES2022})
const {generateVariants,removeVariant,addCustomVariant,validProductPrice,optionalNumber}=Function(...Object.keys(scope),code+';return {generateVariants,removeVariant,addCustomVariant,validProductPrice,optionalNumber}')(...Object.values(scope))
generateVariants()
assert.equal(variantsList.value.length,2)
assert.equal(variantsList.value[0].id,'existing')
assert.equal(variantsList.value[0].quantity,4)
assert.equal(variantsList.value[0].price,500)
assert.equal(variantsList.value[1].price,0)
generateVariants();assert.equal(variantsList.value.length,2)
variantStructureLocked.value=true;form.sizes='M,L';generateVariants();removeVariant(0);addCustomVariant();assert.equal(variantsList.value.length,7);assert.equal(variantsList.value[0].quantity,4);assert.equal(variantsList.value[2].quantity,0);removeVariant(6);assert.equal(variantsList.value.length,6)
assert.equal(validProductPrice.value,true);form.salePrice='';assert.equal(validProductPrice.value,false)
form.salePrice=-10;assert.equal(validProductPrice.value,false)
form.id='legacy';form.salePrice=null;form.price='100 LAK';assert.equal(validProductPrice.value,true)
assert.equal(optionalNumber(''),null);assert.equal(optionalNumber('0'),0)
console.log('PASS product price, unique SKU generation, preserved stock/price and protected stocked keys and append-at-zero')

const overviewSource=piece('function parseProductVariants','const productAutomations')
const overview=Function('setupRequested','formatAmount',ts.transpile(overviewSource,{target:ts.ScriptTarget.ES2022})+';return {catalogVariantOverview,catalogPrice}')({value:false},(v,c)=>`${v} ${c}`)
const item={quantity:4,currency:'LAK',salePrice:100,variants:JSON.stringify([{color:'black',size:'M',quantity:0,price:100},{color:'white',size:'L',quantity:4,price:110}])}
assert.deepEqual(overview.catalogVariantOverview(item).map(x=>x.quantity),[0,4]);assert.equal(overview.catalogPrice(item),'100–110 LAK')
assert.deepEqual(overview.catalogVariantOverview({...item,quantity:null}).map(x=>x.quantity),[null,null]);assert.deepEqual(overview.catalogVariantOverview({...item,quantity:3}).map(x=>x.quantity),[null,null]);assert.deepEqual(overview.catalogVariantOverview({...item,variants:'[null]'}),[])
console.log('PASS variant quantity preview, ranges, unknown and malformed stock evidence')
