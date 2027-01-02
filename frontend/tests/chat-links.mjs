import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/chat-links.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(exports)
const {splitChatLinks,singleNativeChatLink}=exports
let p=splitChatLinks('Order: https://example.invalid/checkout#token. Thanks')
assert.equal(p.filter(x=>x.url).length,1)
assert.equal(p.find(x=>x.url).url,'https://example.invalid/checkout#token')
assert.equal(p.map(x=>x.text).join(''),'Order: https://example.invalid/checkout#token. Thanks')
assert.equal(splitChatLinks('javascript:alert(1)').some(x=>x.url),false)
assert.equal(splitChatLinks('https://user:secret@example.invalid').some(x=>x.url),false)
assert.equal(splitChatLinks('https://app.anousith.express/landing/search_tracking/bill_share?tacking_number=123').find(x=>x.url).host,'app.anousith.express')
console.log('PASS safe clickable customer link parts')

assert.deepEqual(singleNativeChatLink('TEST: https://example.invalid/a.'),{url:'https://example.invalid/a',host:'example.invalid'})
assert.equal(singleNativeChatLink('http://example.invalid/a'),undefined)
assert.equal(singleNativeChatLink('https://example.invalid/a https://example.invalid/b'),undefined)
assert.equal(singleNativeChatLink('https://user:secret@example.invalid'),undefined)
assert.equal(singleNativeChatLink('x'.repeat(650)+' https://example.invalid'),undefined)
console.log('PASS explicit single native CTA link validation')

const composer={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/chat-composer.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(composer)
assert.equal(composer.canSubmitComposer({key:'Enter'}),true)
assert.equal(composer.canSubmitComposer({key:'Enter',isComposing:true}),false)
assert.equal(composer.canSubmitComposer({key:'Enter',keyCode:229}),false)
assert.equal(composer.canSubmitComposer({key:'Enter',shiftKey:true}),false)
assert.equal(composer.shouldClearComposerDraft('old','old',false),true)
assert.equal(composer.shouldClearComposerDraft('new draft','old',false),false)
assert.equal(composer.shouldClearComposerDraft('draft','draft',true),false)
console.log('PASS composer IME and in-flight draft protection')

const liveChat=readFileSync(new URL('../pages/live-chat.vue',import.meta.url),'utf8')
assert.match(liveChat,/<textarea\s+ref="composerInput"/)
assert.match(liveChat,/inputmode="text"\s+enterkeyhint="send"/)
assert.match(liveChat,/watch\(\[composerInput,inputMessage\],fitComposer/)
assert.doesNotMatch(liveChat,/mobile-business-actions/)
assert.doesNotMatch(liveChat,/ChatWebKeyboard|webKeyboardMode/)
assert.match(liveChat,/v-if="!mobileInbox\|\|!activeSender" class="chat-sidebar"/)
assert.match(liveChat,/savedConversationScroll/)
assert.match(liveChat,/nextTick\(\(\)=>\{if\(activeSender.value===senderId\)focusComposer\(\)\}\)/)
assert.match(liveChat,/const goBackToList = \(\) => \{\s*composerInput.value\?\.blur\(\)/)
assert.match(liveChat,/v-memo="\[msg,joinsPrevious,joinsNext,activeSenderSummary\?\.senderPic,locale,isMounted\]"/)
console.log('PASS native composer and mobile message rendering isolation')

const enqueue=composer.createConversationSendQueue()
let release
const pending=new Promise(resolve=>{release=resolve})
const order=[]
const a=enqueue('shop:customer-a',async()=>{order.push('A1');await pending;order.push('A1 done')})
const a2=enqueue('shop:customer-a',async()=>{order.push('A2')})
const b=enqueue('shop:customer-b',async()=>{order.push('B1')})
await b
assert.deepEqual(order,['A1','B1'])
release()
await Promise.all([a,a2])
assert.deepEqual(order,['A1','B1','A1 done','A2'])
assert.match(liveChat,/reply_set_attempt_id:attempt/)
assert.doesNotMatch(liveChat,/selectCode\(item, false\)|selectCode\(codeItem, false\)/)
const replyQueue=liveChat.split('function queueReplySet(')[1].split('const mediaLibraryOpen')[0]
assert.doesNotMatch(replyQueue,/fetchHistoryAndLeads|sending\.value/)
assert.match(replyQueue,/mergeMessages\(res\.message_events/)
console.log('PASS independent customer sends and direct reply-set action')


// Both native button and saved media share the same independent per-customer
// queue; the library closes after enqueue and the composer remains enabled.
const actionSource=liveChat.slice(liveChat.indexOf('function queueChatAction('),liveChat.indexOf('function sendNativeButton(')).replace('import.meta.client','true')
const {ref}=await import('vue')
const {randomUUID}=await import('node:crypto')
const actionQueue=composer.createConversationSendQueue()
const outbox=ref([]),guards=ref({}),acknowledged=[],requests=[]
let releaseAction
const slowAction=new Promise(resolve=>{releaseAction=resolve})
const mock={canReply:ref(true),activeAccount:ref({id:'shop'}),user:ref({id:'actor'}),pendingOutbox:outbox,actionAttempts:guards,chatActionBlocked:key=>!!guards.value[key],crypto:{randomUUID},loadError:ref(''),sendSuccessNotice:ref(''),scrollToBottom:()=>{},queueConversationSend:actionQueue,setTimeout:()=>{},mergeMessages:events=>acknowledged.push(...events),$fetch:async(path,opts)=>{
  assert.equal(path,'/api/proxy/api/v1/chat/send');assert.equal(opts.retry,0);assert.equal(opts.headers['X-Packdee-Workspace'],'shop')
  requests.push(opts.body)
  if(opts.body.recipient_id==='a')await slowAction
  if(opts.body.recipient_id==='c')throw {statusCode:502}
  return {status:'success',button_sent:!!opts.body.button_url,message_event:{mid:'packdee-action:'+opts.body.client_action_id,page_id:opts.body.page_id,sender_id:opts.body.recipient_id}}
}}
const queueAction=Function(...Object.keys(mock),ts.transpile(actionSource,{target:ts.ScriptTarget.ES2022})+';return queueChatAction')(...Object.values(mock))
const target=recipient=>({workspace:'shop',actor:'actor',conversation:recipient,pageId:'page',recipientId:recipient})
assert.equal(queueAction(target('a'),'a:button',{message:'https://example.invalid/a',button_url:'https://example.invalid/a',button_title:'Open Link'},'text','https://example.invalid/a'),true)
assert.equal(queueAction(target('a'),'a:button',{message:'https://example.invalid/a',button_url:'https://example.invalid/a'},'text','https://example.invalid/a'),false)
assert.equal(queueAction(target('b'),'b:media',{media_id:'asset'},'image','https://example.invalid/asset.png'),true)
await new Promise(resolve=>setImmediate(resolve))
assert.equal(requests.length,2);assert.equal(acknowledged.length,1);assert.equal(outbox.value.length,1);assert.equal(outbox.value[0].sender_id,'a')
assert.equal(requests[1].media_id,'asset');assert.ok(requests[1].client_action_id)
releaseAction();await new Promise(resolve=>setImmediate(resolve));assert.equal(acknowledged.length,2);assert.equal(outbox.value.length,0)
assert.equal(queueAction(target('c'),'c:media',{media_id:'asset'},'image','https://example.invalid/asset.png'),true)
await new Promise(resolve=>setImmediate(resolve));assert.equal(outbox.value[0].localState,'unknown');assert.equal(requests.length,3)
assert.equal(queueAction(target('c'),'c:media',{media_id:'asset'},'image','https://example.invalid/asset.png'),false)
assert.doesNotMatch(actionSource,/fetchHistoryAndLeads|sending\.value/)
console.log('PASS native link and saved media queues share per-customer ordering, immediate pending display, confirmed merge and duplicate guard')

const catalog={}
new Function('exports',ts.transpile(readFileSync(new URL('../utils/chat-catalog.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(catalog)
assert.equal(catalog.verifiedChatCatalog({items:[]},'replies'),null)
assert.equal(catalog.verifiedChatCatalog([null],'replies'),null)
assert.deepEqual(catalog.verifiedChatCatalog([], 'replies'),[])
assert.deepEqual(catalog.verifiedChatCatalog([{id:'r',name:'Reply',code:'CODE'}],'replies'),[{id:'r',name:'Reply',code:'CODE'}])
assert.equal(catalog.verifiedChatCatalog([{id:'r',name:'Reply',code:5}],'replies'),null)
assert.equal(catalog.verifiedChatCatalog([{id:'r',name:'Reply'},{id:'r',name:'Duplicate'}],'replies'),null)
assert.equal(catalog.verifiedChatCatalog({items:null},'products'),null)
assert.equal(catalog.verifiedChatCatalog({items:[{id:'p',name:'Shirt',price:100}]},'products'),null)
assert.deepEqual(catalog.verifiedChatCatalog({items:[{id:'p',name:'Shirt',price:'100000',salePrice:100000}]},'products'),[{id:'p',name:'Shirt',price:'100000',salePrice:100000}])
assert.deepEqual(catalog.verifiedChatCatalog({items:[]},'channels'),[])
assert.equal(catalog.verifiedChatCatalog({items:[{id:'page',phoneNumber:123}]},'channels'),null)
assert.equal(catalog.explicitChatCode('/PROMO'),true)
assert.equal(catalog.explicitChatCode('Hello customer'),false)
assert.match(liveChat,/catalogProblems\.length/)
assert.match(liveChat,/codeCatalogUnavailable\.value&&explicitChatCode\(text\)/)
assert.doesNotMatch(liveChat,/160-xx-xxxxxx|xxx-x-xxxxx-x|META STORE/)
assert.doesNotMatch(liveChat,/The item is currently in stock|Your order is confirmed and being prepared/)
console.log('PASS malformed optional chat catalogs fail visibly without crashing, quick-code safety, no fabricated payment or stock/order claims')

const nestedTeam=[{account:{id:'shop'},role:'owner',user:{id:'user-a',name:'QA'}}]
assert.deepEqual(catalog.verifiedChatCatalog(nestedTeam,'team'),nestedTeam)
assert.equal(catalog.chatTeamUserId(nestedTeam[0]),'user-a')
assert.equal(catalog.verifiedChatCatalog([...nestedTeam,{role:'admin',user:{id:'user-a'}}],'team'),null)
assert.equal(catalog.verifiedChatCatalog([{role:'owner',user:null}],'team'),null)
console.log('PASS actual nested team API contract uses user identity, rejects duplicate or malformed users')
assert.match(liveChat,/has-chat-draft.*chatOrderSuggestion/)
assert.match(liveChat,/Review chat order draft/)
console.log('PASS draft attention indicator stays within header order control while keyboard open')
