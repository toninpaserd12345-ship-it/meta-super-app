import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
import {ref, computed} from 'vue'
const source=readFileSync(new URL('../pages/replies/[id].vue',import.meta.url),'utf8')
const piece=(a,b)=>source.slice(source.indexOf(a),source.indexOf(b,source.indexOf(a)))
const items=ref([{id:'persisted-1',editorKey:'original',type:'text',content:'hello',orderIndex:0,isEnabled:true},{id:'persisted-2',editorKey:'other',type:'image',content:'https://fixture.invalid/p.png',orderIndex:1,isEnabled:true}])
const replySet=ref({id:'set',name:'QA',items:items.value.map(i=>({...i}))})
const name=ref('QA'),canEdit=ref(true),saving=ref(false),uploadingIndex=ref(-1),recordingIndex=ref(-1),requestingMic=ref(false),libraryOpen=ref(false),libraryKind=ref(),libraryTarget=ref('')
const scope={isNew:false,createdSetId:ref(''),items,replySet,name,canEdit,saving,uploadingIndex,recordingIndex,requestingMic,libraryOpen,libraryKind,libraryTarget,editorDisposed:false,computed,tr:(_lo,_th,en)=>en,keyForEditor:(()=>{let n=0;return()=> 'new-'+(++n)})()}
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

const newItems=ref([{editorKey:'blank',type:'text',content:'',orderIndex:0,isEnabled:true}])
const createID=ref(''),newName=ref(''),newSaving=ref(false)
const requests=[],routes=[]
let failCreate=true
const newScope={...scope,isNew:true,createdSetId:createID,items:newItems,name:newName,replySet:ref(null),saving:newSaving,
 canEdit:ref(true),uploadingIndex:ref(-1),recordingIndex:ref(-1),requestingMic:ref(false),libraryOpen:ref(false),
 editorAccountId:'fixture-shop',notice:ref(''),noticeType:ref(''),errorMessage:e=>String(e),clearApiCache:()=>{},
 router:{replace:async path=>routes.push(path)},refresh:async()=>{throw Error('new create must not use old refresh')},
 $fetch:async(path,options)=>{requests.push({path,options});if(failCreate)throw Error('fixture failure');return {id:'new-set',items:options.body.items}},
}
const createJs=ts.transpile((piece('const validMediaUrl','function acceptFor')+piece('async function saveChanges','function closeTransientReplyOverlay')).replaceAll('import.meta.client','false'),{target:ts.ScriptTarget.ES2022})
const create=Function(...Object.keys(newScope),createJs+';return {addItem,canSave,saveChanges,changed}')(...Object.values(newScope))
assert.equal(create.changed.value,false)
create.addItem('image');assert.equal(newItems.value.length,1);assert.equal(newItems.value[0].type,'image')
newItems.value[0].content='https://fixture.invalid/image.png';newName.value='One screen'
create.addItem('text');newItems.value[1].content='Second'
assert.equal(create.canSave.value,true)
await create.saveChanges();assert.equal(newItems.value.length,2);assert.equal(createID.value,'');assert.equal(routes.length,0)
failCreate=false;await create.saveChanges();assert.equal(createID.value,'new-set');assert.deepEqual(routes,['/replies/new-set'])
assert.equal(requests.length,2);for(const request of requests){assert.equal(request.path,'/api/proxy/api/v1/replies');assert.equal(request.options.method,'POST');assert.equal(request.options.retry,0);assert.equal(request.options.headers['X-Packdee-Workspace'],'fixture-shop');assert.deepEqual(request.options.body.items.map(x=>x.type),['image','text'])}
await create.saveChanges();assert.equal(requests.length,2)
console.log('PASS single-page create validates all content, one POST, retains failed draft, avoids duplicate after success')

const transientLibraryOpen=ref(true),transientViewerOpen=ref(false)
let closeRequests=0
const libraryRef=ref({requestClose:()=>{closeRequests++;transientLibraryOpen.value=false;return true}})
const transient=Function('libraryOpen','viewerOpen','libraryRef',ts.transpile(piece('function closeTransientReplyOverlay','onBeforeRouteUpdate'),{target:ts.ScriptTarget.ES2022})+';return closeTransientReplyOverlay')(transientLibraryOpen,transientViewerOpen,libraryRef)
assert.equal(transient(),false);assert.equal(closeRequests,1);assert.equal(transientLibraryOpen.value,false)
transientViewerOpen.value=true;assert.equal(transient(),false);assert.equal(transientViewerOpen.value,false)
assert.equal(transient(),true)
console.log('PASS temporary media overlays close before leaving reply editor')
