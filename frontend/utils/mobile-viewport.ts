/** Avoid treating browser chrome changes or pinch zoom as the software keyboard. */
export function keyboardViewport(input: { width: number; layoutHeight: number; normalHeight: number; visualHeight: number; offsetTop: number; scale: number; editing: boolean }) {
  const {width, layoutHeight, normalHeight, visualHeight, offsetTop, scale, editing} = input
  const keyboard = width <= 640 && editing && Math.abs(scale-1)<0.02 && visualHeight>0 && Math.max(layoutHeight,normalHeight)-visualHeight>100
  return { keyboard, height: keyboard?Math.floor(visualHeight):null, top:keyboard?Math.max(0,Math.floor(offsetTop)):0 }
}
