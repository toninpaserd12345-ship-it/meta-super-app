export type KeyboardLanguage='lo'|'th'|'en'
// Layouts follow the familiar mobile Lao and Thai rows, with separate symbols.
const lo=[['ຢ','ຟ','ໂ','ຖ','ຸ','ູ','ຄ','ຕ','ຈ','ຂ','ຊ','ໍ'],['ົ','ໄ','ຳ','ພ','ະ','ິ','ີ','ຮ','ນ','ຍ','ບ','ລ'],['ັ','ຫ','ກ','ດ','ເ','້','່','າ','ສ','ວ','ງ'],['ຜ','ປ','ແ','ອ','ຶ','ື','ທ','ມ','ໃ','ຝ']]
const loShift=[['໌','ຼ','ຣ','ໜ','ຽ','ຫຼ','໊','໋','ຯ','ໆ','ໝ'],['ັ້','ິ້','ີ້','ຶ້','ື້','ົ້','ໍ່','໑','໒','໓','໔'],['໕','໖','໗','໘','໙','໐','!','?','₭']]
const th=[['ๅ','/','-','ภ','ถ','ุ','ึ','ค','ต','จ','ข','ช'],['ๆ','ไ','ำ','พ','ะ','ั','ี','ร','น','ย','บ','ล'],['ฟ','ห','ก','ด','เ','้','่','า','ส','ว','ง','ฃ'],['ผ','ป','แ','อ','ิ','ื','ท','ม','ใ','ฝ']]
const thShift=[['+','๑','๒','๓','๔','ู','฿','๕','๖','๗','๘','๙'],['๐','"','ฎ','ฑ','ธ','ํ','๊','ณ','ฯ','ญ','ฐ','ฅ'],['ฤ','ฆ','ฏ','โ','ฌ','็','๋','ษ','ศ','ซ','.'],['(',')','ฉ','ฮ','ฺ','์','?','ฒ','ฬ','ฦ']]
const en=[Array.from('qwertyuiop'),Array.from('asdfghjkl'),Array.from('zxcvbnm')]
const symbols=[Array.from('1234567890'),['@','#','₭','%','&','-','+','(',')','/'],['*','"',"'",':',';','!','?','.',',','_'],['😊','😍','😂','🙏','❤️','👍','🎉','📦','✅','💬']]
export function keyboardRows(language:KeyboardLanguage,shift:boolean,numeric:boolean):string[][]{
 if(numeric)return symbols
 if(language==='lo')return shift?loShift:lo
 if(language==='th')return shift?thShift:th
 return shift?en.map(r=>r.map(ch=>ch.toUpperCase())):en
}
export function preferWebKeyboard(userAgent:string,saved:string|null){return saved==='web'||(saved!=='native'&&/iPhone|iPod/i.test(userAgent))}
export function applyKeyboardEdit(value:string,start:number,end:number,key:string,literal=false){
 const a=Math.max(0,Math.min(start,end,value.length)),b=Math.max(a,Math.min(Math.max(start,end),value.length))
 if(!literal&&key==='Backspace'){
  if(a!==b)return {value:value.slice(0,a)+value.slice(b),cursor:a}
  let previous=Array.from(value.slice(0,a)).pop()||''
  // Keep Lao/Thai combining marks individually editable; delete emoji as one grapheme.
  if(typeof Intl.Segmenter==='function'&&previous&&!/[\u0E00-\u0EFF]/u.test(previous)){
   const last=Array.from(new Intl.Segmenter(undefined,{granularity:'grapheme'}).segment(value.slice(0,a))).pop()?.segment||''
   if(/\p{Extended_Pictographic}|\p{Regional_Indicator}|\u20e3/u.test(last))previous=last
  }
  const cursor=a-previous.length;return {value:value.slice(0,cursor)+value.slice(b),cursor}
 }
 if(!literal&&(key==='ArrowLeft'||key==='ArrowRight')){
  const cursor=a!==b?(key==='ArrowLeft'?a:b):key==='ArrowLeft'?a-(Array.from(value.slice(0,a)).pop()?.length||0):a+(Array.from(value.slice(a))[0]?.length||0)
  return {value,cursor}
 }
 return {value:value.slice(0,a)+key+value.slice(b),cursor:a+key.length}
}

export function keyboardPlatform(userAgent:string):'ios'|'android'{return /Android/i.test(userAgent)?'android':'ios'}
export function nextKeyboardLanguage(language:KeyboardLanguage):KeyboardLanguage{return language==='lo'?'th':language==='th'?'en':'lo'}
export function keyboardEmojiRows(){return [['😀','😃','😊','😂','😍','🥰','😘','😉'],['😅','🥹','😭','😢','😎','🤔','🙌','🙏'],['❤️','👍','👌','✌️','💖','🎉','✅','❌'],['📦','🚚','💬','💰','📱','🛒','✨']]}

export function shouldOpenWebKeyboardOnConversation(conversation:string|null,mobile:boolean,webMode:boolean){return !!conversation&&mobile&&webMode}
