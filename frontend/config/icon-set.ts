import { h, mergeProps, type FunctionalComponent } from 'vue'
import type { IconProps, IconSet } from 'vuetify'
import { mdi } from 'vuetify/iconsets/mdi'
import { packdeeGlyphs } from './icon-glyphs'

// Preserve every existing icon contract and Vuetify alias. Native Meta
// brand marks and less common legacy icons fall back to the existing font.
const PackdeeIcon: FunctionalComponent<IconProps> = (props,{attrs,slots})=>{
  const name=typeof props.icon==='string'?props.icon:''
  const d=packdeeGlyphs[name]
  if(!d)return h(mdi.component,{...attrs,tag:props.tag,icon:props.icon,disabled:props.disabled},slots)
  return h(props.tag,mergeProps(attrs,{class:'packdee-vector-icon','data-packdee-icon':name}),[
    h('svg',{viewBox:'0 0 24 24',width:'1em',height:'1em',fill:'none',stroke:'currentColor','stroke-width':1.75,'stroke-linecap':'round','stroke-linejoin':'round','aria-hidden':'true',focusable:'false',xmlns:'http://www.w3.org/2000/svg'},[
      h('path',{d})
    ])
  ])
}
PackdeeIcon.props=['tag','icon','disabled']
PackdeeIcon.inheritAttrs=false
export const packdeeIcons: IconSet={component:PackdeeIcon}
