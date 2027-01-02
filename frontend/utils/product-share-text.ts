// Match PostgreSQL varchar limits and Go utf8.RuneCountInString.
// UTF-8 bytes are not a character count for Lao, Thai or other scripts.
export function validProductShareText(title:string,price:string,description:string):boolean{
 const length=(value:string)=>Array.from(value.trim()).length
 return length(title)>0&&length(title)<=120&&length(price)<=80&&length(description)<=1000
}
