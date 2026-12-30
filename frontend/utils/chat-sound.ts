// One short original notification tone, no media download or customer data.
type IncomingMessage={inbound?:boolean;mid?:string;seq_id?:number;account_id?:string;page_id?:string;sender_id?:string;platform?:string;type?:string;timestamp?:string}
const seen=new Map<string,number>()
let audio:AudioContext|undefined
export function chatSoundEnabled(){try{return localStorage.getItem('packdee:chat-sound')!=='off'}catch{return true}}
export function setChatSound(enabled:boolean){try{localStorage.setItem('packdee:chat-sound',enabled?'on':'off')}catch{}}
export async function unlockChatSound(){
 if(typeof window==='undefined'||!chatSoundEnabled())return
 try{const AC=window.AudioContext||(window as Window&{webkitAudioContext?:typeof AudioContext}).webkitAudioContext;if(!AC)return;audio=audio||new AC();if(audio.state==='suspended')await audio.resume()}catch{}
}
export function incomingSoundKey(workspace:string,event:IncomingMessage){
 if(!workspace||event.account_id!==workspace||event.inbound!==true||event.platform==='system'||event.platform==='unknown'||event.type==='lead_alert'||event.type==='order_created')return ''
 const identity=event.mid||event.seq_id||[event.sender_id,event.timestamp,event.type].join('|')
 if(!identity)return ''
 let hash=2166136261;for(const c of `${workspace}|${event.page_id}|${event.platform}|${identity}`)hash=Math.imul(hash^c.charCodeAt(0),16777619)
 return 'packdee:chat-alert:'+String(hash>>>0)
}
export function alertIncomingMessage(workspace:string,event:IncomingMessage){
 if(typeof window==='undefined'||!chatSoundEnabled()||audio?.state!=='running')return
 const key=incomingSoundKey(workspace,event);if(!key)return
 const now=Date.now();if((seen.get(key)||0)>now-120_000)return
 try{let recent:Record<string,number>=JSON.parse(localStorage.getItem('packdee:chat-alerts')||'{}');if((recent[key]||0)>now-120_000)return;recent=Object.fromEntries(Object.entries(recent).filter(([,v])=>v>now-120_000).slice(-250));recent[key]=now;localStorage.setItem('packdee:chat-alerts',JSON.stringify(recent))}catch{}
 seen.set(key,now);if(seen.size>512)for(const [k,v]of seen)if(v<now-120_000||seen.size>512)seen.delete(k)
 try{const start=audio.currentTime;for(const [i,hz] of [660,880].entries()){const oscillator=audio.createOscillator(),gain=audio.createGain(),t=start+i*.115;oscillator.type='sine';oscillator.frequency.value=hz;gain.gain.setValueAtTime(0.001,t);gain.gain.exponentialRampToValueAtTime(.13,t+.012);gain.gain.exponentialRampToValueAtTime(.001,t+.1);oscillator.connect(gain).connect(audio.destination);oscillator.start(t);oscillator.stop(t+.11)}}catch{}
}
