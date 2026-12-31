/** Avoid treating browser chrome changes or pinch zoom as the software keyboard. */
export function keyboardViewport(input: { width: number; layoutHeight: number; normalHeight: number; visualHeight: number; offsetTop: number; scale: number; editing: boolean; wasKeyboardOpen?: boolean }) {
  const {width, layoutHeight, normalHeight, visualHeight, offsetTop, scale, editing} = input
  const keyboard = width <= 640 && (editing||input.wasKeyboardOpen===true) && Math.abs(scale-1)<0.02 && visualHeight>0 && Math.max(layoutHeight,normalHeight)-visualHeight>100
  return { keyboard, height: keyboard?Math.floor(visualHeight):null, top:keyboard?Math.max(0,Math.floor(offsetTop)):0 }
}

/** Follow the visual viewport independently of focus so an iOS blur during
 * keyboard animation does not immediately restore the tall conversation. */
export function conversationViewportHeight(layoutHeight:number,visualHeight:number,scale:number){
  if(Math.abs(scale-1)>=0.02||!Number.isFinite(visualHeight)||visualHeight<=0)return Math.max(1,Math.floor(layoutHeight))
  return Math.max(1,Math.floor(Math.min(layoutHeight,visualHeight)))
}

/** A standalone iOS web app can pan the visual viewport without resizing
 * the layout viewport. The fixed chat surface must track that visual top. */
export function conversationViewportTop(offsetTop:number,scale:number){
  if(Math.abs(scale-1)>=0.02||!Number.isFinite(offsetTop))return 0
  return Math.max(0,Math.floor(offsetTop))
}
