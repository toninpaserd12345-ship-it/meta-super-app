import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import ts from 'typescript'
const exports={};const storage=new Map();let tones=0
class FakeAudio {state='running';currentTime=0;destination={};async resume(){}createOscillator(){return {frequency:{value:0},connect(){return {connect(){}}},start(){tones++},stop(){}}}createGain(){return {gain:{setValueAtTime(){},exponentialRampToValueAtTime(){}},connect(){}}}}
const window={AudioContext:FakeAudio},localStorage={getItem:k=>storage.get(k)||null,setItem:(k,v)=>storage.set(k,v)}
new Function('exports','window','localStorage', ts.transpile(readFileSync(new URL('../utils/chat-sound.ts',import.meta.url),'utf8'),{module:ts.ModuleKind.CommonJS,target:ts.ScriptTarget.ES2022}))(exports,window,localStorage)
const {alertIncomingMessage,unlockChatSound,setChatSound,incomingSoundKey}=exports
const msg={account_id:'a',platform:'facebook',page_id:'page',sender_id:'test',mid:'1',timestamp:'1',type:'text',inbound:true}
await unlockChatSound();alertIncomingMessage('a',msg);alertIncomingMessage('a',msg);assert.equal(tones,2)
alertIncomingMessage('a',{...msg,mid:'2',type:'image'});assert.equal(tones,4)
alertIncomingMessage('a',{...msg,mid:'3',inbound:false});alertIncomingMessage('b',{...msg,mid:'4'});alertIncomingMessage('a',{...msg,mid:'5',platform:'system'});assert.equal(tones,4)
setChatSound(false);alertIncomingMessage('a',{...msg,mid:'6'});assert.equal(tones,4);setChatSound(true);alertIncomingMessage('a',{...msg,mid:'7'});assert.equal(tones,6)
assert.equal(incomingSoundKey('a',{...msg,inbound:false}),'');assert.notEqual(incomingSoundKey('a',msg),incomingSoundKey('a',{...msg,mid:'8'}))
console.log('PASS incoming text and attachment sound, no duplicate/outbound/other tenant, mute')
