// Exercises the actual page setup against an isolated in-memory API.
// Run with: node frontend/tests/auto-reply-flow.mjs
import { readFile } from 'node:fs/promises'
import { fileURLToPath } from 'node:url'
import { build } from 'esbuild'
import { parse } from '@vue/compiler-sfc'

const root = fileURLToPath(new URL('../', import.meta.url))
const page = await readFile(new URL('../pages/auto-replies.vue', import.meta.url), 'utf8')
const source = parse(page).descriptor.scriptSetup.content.replace("import {onBeforeRouteLeave,onBeforeRouteUpdate} from 'vue-router'","const onBeforeRouteLeave=()=>{},onBeforeRouteUpdate=()=>{};")
const fixtures = `
import {ref,computed,watch,nextTick,reactive} from 'vue';
import assert from 'node:assert/strict';
const onMounted = (fn) => fn();
const definePageMeta = () => {};
const qaRoute = reactive({path:"/auto-replies",fullPath:"/auto-replies",query:{}});const useRoute=()=>qaRoute;
const useRouter=()=>({currentRoute:{value:qaRoute},options:{history:{state:{}}},push:async()=>{},replace:async()=>{},back:()=>{}});
const clearApiCache = () => {};
const createError = (err) => new Error(err.statusMessage);
const qaAccount = ref({id:'qa-tenant'});
const qaUser = ref({id:'qa-user'});
const qaCan = () => true;
const useAuth = () => ({can:qaCan,user:qaUser,activeAccount:qaAccount});
const useLocale = () => ({t:(v)=>v,l:(v)=>v.en});
const store = new Map();
globalThis.localStorage = {getItem:k=>store.get(k)||null,setItem:(k,v)=>store.set(k,v),removeItem:k=>store.delete(k)};
globalThis.window = {scrollTo:()=>{}};
globalThis.confirm = () => true;
const fixturePages = [{id:'pg',name:'QA Page',connected:true,tokenReady:true}];
const fixtureProducts = [{id:'p',name:'QA product',price:'100 LAK',description:'QA'}];
const fixtureSets = [{id:'r',name:'QA sequence',items:[{type:'text',content:'Second',orderIndex:2,isEnabled:true},{type:'text',content:'Hello {{product.name}}',orderIndex:0,isEnabled:true},{type:'image',content:'https://example.test/image.jpg',orderIndex:1,isEnabled:true},{type:'text',content:'disabled',orderIndex:3,isEnabled:false}]}];
let fixtureFlows = [];
let calls = [];
const useApi = async (url) => {
  const get = () => url.endsWith('/products') ? {items:fixtureProducts} : url.endsWith('/replies') ? fixtureSets : url.split('?')[0].endsWith('/meta/pages') ? {items:fixturePages} : {items:fixtureFlows};
  const data = ref(get());
  return {data,pending:ref(false),error:ref(null),refresh:async()=>{data.value=get()}};
};
const fetchFixtures = async (url, options) => {
  calls.push({url,options});
  if(url.endsWith('/posts')) return {items:[{id:'pg_1',message:'One'},{id:'pg_2',message:'Two'}]};
  if(url.endsWith('/ad-accounts')) return {items:[{id:'act_1',name:'QA Ads'}]};
  if(url.endsWith('/campaigns')) return {items:[{id:'c1',name:'Campaign 1'},{id:'c2',name:'Campaign 2'}]};
  if(url.endsWith('/ads')) return {items:[{id:'ad1',name:'Ad 1'}]};
  if(url.endsWith('/automations') && options?.method==='POST') { const result={...options.body,id:'flow'+(fixtureFlows.length+1),isActive:true};fixtureFlows=[...fixtureFlows,result];return result; }
  if(url.endsWith('/status')) { const id=url.split('/').at(-2);fixtureFlows=fixtureFlows.map(f=>f.id===id?{...f,isActive:options.body.isActive}:f);return {}; }
  if(options?.method==='PUT') { const id=url.split('/').at(-1);fixtureFlows=fixtureFlows.map(f=>f.id===id?{...f,...options.body,isActive:options.body.activate || f.isActive}:f);return fixtureFlows.find(f=>f.id===id); }
  throw Error('Unexpected request '+url);
};
const $fetch=fetchFixtures;
`
const tests = `
qaRoute.query.replySet='r';assert.equal(contextSet.value.id,'r');openContextEditor();assert.equal(draft.value.replySetId,'r');assert.equal(calls.length,0);clearDraft();view.value='list';qaRoute.query.replySet='outside';assert.equal(contextSet.value,undefined);qaRoute.query={};
openEditor();
assert.equal(savedDraft.value,null);assert.equal(store.size,0);
saveDraft();assert.equal(view.value,'list');assert.equal(savedDraft.value,null);
openEditor();
draft.value.name='Synthetic campaign rule';
picker.value='page';pick('pg');
changeTab('post');await loadTargets();
assert.equal(choices.value.length,2);
toggleTarget(choices.value[0]);toggleTarget(choices.value[1]);
changeTab('campaign');await loadTargets();
toggleTarget(choices.value[0]);toggleTarget(choices.value[1]);
assert.equal(draft.value.targets.length,4);
changeTab('ad');await loadTargets();
toggleTarget(choices.value[0]);assert.equal(overlap.value,true);assert.equal(firstReady.value,false);
toggleTarget(choices.value[0]);assert.equal(overlap.value,false);
selectedOnly.value=true;assert.equal(visibleChoices.value.length,4);
toggleTarget(visibleChoices.value[1]);assert.equal(draft.value.targets.length,3);
assert.equal(firstReady.value,true);
picker.value='product';pick('p');picker.value='set';pick('r');
assert.equal(secondReady.value,true);assert.deepEqual(messages.value.map(m=>m.orderIndex),[0,1,2]);
assert.equal(renderedContent(messages.value[0].content),'Hello QA product');
assert.equal(commentPrivatePreview.value,'Hello QA product\\n\\nSecond');
assert.equal(ready.value,true);
await nextTick();persistDraft();saveDraft();
assert.equal(calls.filter(c=>c.options?.method).length,0);
assert.equal(savedDraft.value.targets.length,3);
assert.equal(store.has('packdee.auto-reply.draft.v1:qa-user:qa-tenant'),true);
assert.equal(store.has('packdee.auto-reply.draft.v1:qa-user:other-tenant'),false);
savedDraft.value=null;readDraft();resumeDraft();assert.equal(draft.value.targets.length,3);
previewFlow.value=null;preview.value=true;
assert.equal(testMessages.value.length,3);
assert.equal(calls.filter(c=>c.options?.method).length,0);
preview.value=false;
await activate();
assert.equal(fixtureFlows.length,1);assert.equal(fixtureFlows[0].targets.length,3);assert.equal(fixtureFlows[0].isActive,true);
await changeStatus(fixtureFlows[0],false);assert.equal(fixtureFlows[0].isActive,false);
openEditor(fixtureFlows[0]);draft.value.name='Edited QA';assert.equal(ready.value,true);
const beforeEdit = calls.length;
await activate();
const editWrites = calls.slice(beforeEdit).filter(call => call.options?.method);
assert.deepEqual(editWrites.map(call => call.options.method), ['PUT']);
assert.equal(editWrites[0].options.body.activate, true);
assert.equal(fixtureFlows.length,1);assert.equal(fixtureFlows[0].name,'Edited QA');assert.equal(fixtureFlows[0].isActive,true);
openEditor(fixtureFlows[0],true);assert.equal(draft.value.editingId,'');assert.equal(conflicts.value.length,3);assert.equal(ready.value,false);
await activate();assert.equal(fixtureFlows.length,1);
assert.equal(formatPlainProductPrice('299000 LAK'),'299,000 LAK');
assert.equal(formatPlainProductPrice('1234.50 USD'),'1,234.50 USD');
assert.equal(formatPlainProductPrice('special 299000 LAK'),'special 299000 LAK');
assert.equal(choiceTitle({name:'Same campaign',id:'123456'}),'Same campaign · ID 123456');
console.log('PASS: synthetic multi-post/campaign selection, removal, message ordering, product variables, local draft save/reload, non-sending preview, activation, pause/edit/reactivate, duplicate conflict.');
`
const result = await build({
  stdin: { contents: fixtures + '\n' + source + '\n' + tests, resolveDir: root, loader: 'ts' },
  bundle: true,
  alias: {'~':root},
  platform: 'node',
  format: 'esm',
  write: false,
  define: { 'import.meta.client': 'true' },
  logLevel: 'warning',
})
await import('data:text/javascript;base64,' + Buffer.from(result.outputFiles[0].contents).toString('base64'))
