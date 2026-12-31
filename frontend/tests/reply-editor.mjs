import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
import {ref, computed} from 'vue'
const source=readFileSync(new URL('../pages/replies/[id].vue',import.meta.url),'utf8')
const piece=(a,b)=>source.slice(source.indexOf(a),source.indexOf(b,source.indexOf(a)))
const items=ref([{id:'persisted-1',editorKey:'original',type:'text',content:'hello',orderIndex:0,isEnabled:true},{id:'persisted-2',editorKey:'other',type:'image',content:'https://fixture.invalid/p.png',orderIndex:1,isEnabled:true}])
const replySet=ref({id:'set',name:'QA',items:items.value.map(i=>({...i}))})
const name=ref('QA'),canEdit=ref(true),saving=ref(false),uploadingIndex=ref(-1),recordingIndex=ref(-1),requestingMic=ref(false),libraryOpen=ref(false),libraryKind=ref(),libraryTarget=ref('')
const scope={items,replySet,name,canEdit,saving,uploadingIndex,recordingIndex,requestingMic,libraryOpen,libraryKind,libraryTarget,editorDisposed:false,computed,tr:(_lo,_th,en)=>en,keyForEditor:(()=>{let n=0;return()=> 'new-'+(++n)})()}
const js=ts.transpile((piece('const validMediaUrl','function acceptFor')+piece('function openReplyLibrary','function triggerNativeUpload')).replaceAll('import.meta.client','false'),{target:ts.ScriptTarget.ES2022})
const f=Function(...Object.keys(scope),js+';return {moveItem,duplicateItem,addItem,removeItem,insertVariable,canSave,cleanItems,changed,validMediaUrl,openReplyLibrary,chooseReplyMedia}')(...Object.values(scope))
assert.equal(f.changed.value,false)
f.duplicateItem(0);assert.equal(items.value.length,3);assert.notEqual(items.value[1].editorKey,items.value[0].editorKey);assert.equal(items.value[1].id,undefined);assert.equal(f.changed.value,true)
f.moveItem(1,1);assert.equal(items.value[2].content,'hello');assert.deepEqual(f.cleanItems().map(i=>i.orderIndex),[0,1,2]);assert.ok(f.cleanItems().every(i=>!('editorKey' in i)))
uploadingIndex.value=1;f.removeItem(0);f.moveItem(0,1);f.duplicateItem(0);assert.equal(items.value.length,3);assert.equal(items.value[0].editorKey,'original')
uploadingIndex.value=-1;canEdit.value=false;f.removeItem(0);f.insertVariable(0,'changed');assert.equal(items.value[0].content,'hello')
canEdit.value=true;items.value[1].content='http://fixture.invalid/p.png';assert.equal(f.canSave.value,false)
items.value[1].content='https://';assert.equal(f.canSave.value,false);items.value[1].isEnabled=false;assert.equal(f.canSave.value,true)
assert.equal(f.validMediaUrl('https://user:pass@example.invalid/p.png'),false)
assert.equal(f.validMediaUrl('https://example.invalid/p.png'),true)
items.value[1].isEnabled=true;f.openReplyLibrary(1);assert.equal(libraryKind.value,'image');assert.throws(()=>f.chooseReplyMedia({id:'other',kind:'audio',url:'https://example.invalid/a.mp3'}));f.chooseReplyMedia({id:'fixture',kind:'image',url:'https://example.invalid/reused.png'});assert.equal(items.value[1].content,'https://example.invalid/reused.png');libraryOpen.value=false;
console.log('PASS reply editor identity, duplicate, ordered payload, dirty state, upload/role locks and HTTPS validation')
