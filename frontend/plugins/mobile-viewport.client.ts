import { keyboardViewport } from '~/utils/mobile-viewport'

export default defineNuxtPlugin(() => {
  const root = document.documentElement
  const viewport = window.visualViewport
  let normalHeight=window.innerHeight, normalWidth=window.innerWidth, frame=0
  function update(){
    frame=0
    const width=window.innerWidth
    const active=document.activeElement
    const editing=active instanceof HTMLElement && !active.matches('[disabled],[readonly],[type=checkbox],[type=radio],[type=button],[type=submit],[type=range]') && (active.matches('input,textarea')||active.isContentEditable)
    const height=viewport?.height||window.innerHeight
    if(Math.abs(width-normalWidth)>60){normalWidth=width;normalHeight=window.innerHeight}
    if(!editing && Math.abs((viewport?.scale||1)-1)<0.02)normalHeight=window.innerHeight
    else normalHeight=Math.max(normalHeight,window.innerHeight)
    const state=keyboardViewport({width,layoutHeight:window.innerHeight,normalHeight,visualHeight:height,offsetTop:viewport?.offsetTop||0,scale:viewport?.scale||1,editing})
    root.classList.toggle('packdee-keyboard-open',state.keyboard)
    if(state.height!==null){root.style.setProperty('--packdee-keyboard-height',state.height+'px');root.style.setProperty('--packdee-keyboard-top',state.top+'px')}
    else{root.style.removeProperty('--packdee-keyboard-height');root.style.removeProperty('--packdee-keyboard-top')}
  }
  function schedule(){if(!frame)frame=requestAnimationFrame(update)}
  viewport?.addEventListener('resize',schedule,{passive:true})
  viewport?.addEventListener('scroll',schedule,{passive:true})
  window.addEventListener('resize',schedule,{passive:true})
  document.addEventListener('focusin',schedule)
  document.addEventListener('focusout',schedule)
  schedule()
  if(import.meta.hot)import.meta.hot.dispose(()=>{if(frame)cancelAnimationFrame(frame);viewport?.removeEventListener('resize',schedule);viewport?.removeEventListener('scroll',schedule);window.removeEventListener('resize',schedule);document.removeEventListener('focusin',schedule);document.removeEventListener('focusout',schedule);root.classList.remove('packdee-keyboard-open');root.style.removeProperty('--packdee-keyboard-height');root.style.removeProperty('--packdee-keyboard-top')})
})
