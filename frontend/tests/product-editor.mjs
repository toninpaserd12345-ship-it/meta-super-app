import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
import {ref, reactive, computed} from 'vue'
const source=readFileSync(new URL('../pages/products/index.vue',import.meta.url),'utf8')
const piece=(a,b)=>source.slice(source.indexOf(a),source.indexOf(b,source.indexOf(a)))
const form=reactive({id:'',code:'TEST',salePrice:0,price:'',colors:'black, black, white',sizes:'',quantity:0,variants:''})
const variantsList=ref([{id:'existing',color:'black',size:'-',quantity:4,price:500,sku:'TEST-B'}])
const variantStructureLocked=ref(false)
const scope={form,variantsList,variantStructureLocked,computed}
const code=ts.transpile(piece('const optionalNumber','const deleteDialog')+piece('function generateVariants','function parseProductVariants'),{target:ts.ScriptTarget.ES2022})
const {generateVariants,removeVariant,addCustomVariant,validProductPrice,optionalNumber}=Function(...Object.keys(scope),code+';return {generateVariants,removeVariant,addCustomVariant,validProductPrice,optionalNumber}')(...Object.values(scope))
generateVariants()
assert.equal(variantsList.value.length,2)
assert.equal(variantsList.value[0].id,'existing')
assert.equal(variantsList.value[0].quantity,4)
assert.equal(variantsList.value[0].price,500)
assert.equal(variantsList.value[1].price,0)
generateVariants();assert.equal(variantsList.value.length,2)
variantStructureLocked.value=true;form.sizes='M,L';generateVariants();removeVariant(0);addCustomVariant();assert.equal(variantsList.value.length,2)
assert.equal(validProductPrice.value,true);form.salePrice='';assert.equal(validProductPrice.value,false)
form.salePrice=-10;assert.equal(validProductPrice.value,false)
form.id='legacy';form.salePrice=null;form.price='100 LAK';assert.equal(validProductPrice.value,true)
assert.equal(optionalNumber(''),null);assert.equal(optionalNumber('0'),0)
console.log('PASS product price, unique SKU generation, preserved stock/price and stocked variant lock')
