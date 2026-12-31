// Locale text is painted by the browser's actual webfont engine (Lao/Thai shaping).
// The Code128 bars are repainted as PDF vector rectangles, not fuzzy raster bars.
export type LabelPaper = 'thermal' | 'a4'
const mm = (n: number) => n * 72 / 25.4
export const parcelPdfPageSize = (paper: LabelPaper): [number,number] =>
  paper === 'a4' ? [mm(210),mm(297)] : [mm(100),mm(150)]

export async function makeParcelPDF(
  articles: HTMLElement[], paper: LabelPaper,
  progress: (done:number,total:number)=>void = ()=>{},
  cancelled: ()=>boolean = ()=>false
): Promise<Uint8Array> {
  if(!articles.length || articles.length>100)throw new Error('Select 1–100 parcels')
  const [{PDFDocument,rgb},{default:html2canvas}] = await Promise.all([import('pdf-lib'),import('html2canvas')])
  await document.fonts.ready
  await Promise.all([400,700].map(weight=>document.fonts.load(weight+' 12px "Noto Sans Lao"','ທ້າວ ໂຕນໄຊ ຂົນສົ່ງ')))
  const pdf=await PDFDocument.create()
  pdf.setTitle('Packdee parcel labels')
  pdf.setCreator('Packdee')
  const [pageWidth,pageHeight]=parcelPdfPageSize(paper)
  const labelWidth=mm(100)
  const x=(pageWidth-labelWidth)/2
  const top=paper==='a4'?mm(10):0
  for (const [index,article] of articles.entries()){
    if(cancelled())throw new Error('Cancelled')
    const original=article.getAttribute('style')
    try{
      // Measure/render at physical paper width even on a narrow phone.
      Object.assign(article.style,{width:'100mm',maxWidth:'none',minHeight:'0',height:'auto',border:'0'})
      const rect=article.getBoundingClientRect()
      const width=Math.ceil(rect.width),height=Math.ceil(rect.height)
      if(!width||!height)throw new Error('Label is not visible')
      const drawHeight=height/width*labelWidth
      if(drawHeight>pageHeight-top-(paper==='a4'?mm(10):0)+0.4)
        throw new Error('LABEL_TOO_LONG')
      const svg=article.querySelector<SVGSVGElement>('.barcode svg')
      const barRect=svg?.getBoundingClientRect()
      const view=svg?.getAttribute('viewBox')?.split(/\s+/).map(Number)
      const bars=Array.from(svg?.querySelectorAll('g rect')||[]).map(bar=>({x:Number(bar.getAttribute('x')),w:Number(bar.getAttribute('width'))}))
      if(!barRect||!view||!bars.length||!view[2]||!barRect.width)throw new Error('Missing barcode')
      const canvas=await html2canvas(article,{
        backgroundColor:'#ffffff',scale:3.125,width,height,
        windowWidth:Math.max(document.documentElement.clientWidth,430),
        logging:false,useCORS:false,removeContainer:true,
      })
      if(cancelled()){canvas.width=0;canvas.height=0;throw new Error('Cancelled')}
      const image=await pdf.embedPng(canvas.toDataURL('image/png'))
      canvas.width=0;canvas.height=0
      const page=pdf.addPage([pageWidth,pageHeight])
      const y=pageHeight-top-drawHeight
      page.drawImage(image,{x,y,width:labelWidth,height:drawHeight})
      // Preserve the measured SVG's exact relative position and quiet zones.
      const k=labelWidth/width
      const bx=x+(barRect.left-rect.left)*k
      const by=pageHeight-top-(barRect.bottom-rect.top)*k
      const bw=barRect.width*k,bh=barRect.height*k
      page.drawRectangle({x:bx,y:by,width:bw,height:bh,color:rgb(1,1,1)})
      for(const bar of bars)page.drawRectangle({x:bx+bar.x/view[2]*bw,y:by,width:bar.w/view[2]*bw,height:bh,color:rgb(0,0,0)})
    }finally{
      if(original===null)article.removeAttribute('style');else article.setAttribute('style',original)
    }
    progress(index+1,articles.length)
  }
  return pdf.save()
}
