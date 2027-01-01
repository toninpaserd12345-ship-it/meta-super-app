// Client-side thermal sales bill. Preserve Lao/Thai shaping with the actual app font.
export async function makeSalesReceiptPDF(article:HTMLElement):Promise<Uint8Array>{
 const [{PDFDocument},{default:html2canvas}]=await Promise.all([import('pdf-lib'),import('html2canvas')])
 await document.fonts.ready
 await Promise.all([400,700].map(weight=>document.fonts.load(weight+' 12px "Noto Sans Lao"','ບິນຂາຍ')))
 const rect=article.getBoundingClientRect()
 const width=Math.ceil(rect.width),height=Math.ceil(rect.height)
 const paperWidth=80*72/25.4
 if(!width||!height||height>12000||height/width*paperWidth>14400)throw new Error('Receipt too long')
 const canvas=await html2canvas(article,{scale:3,backgroundColor:'#fff',width,height,logging:false,useCORS:false,removeContainer:true})
 try{
  const pdf=await PDFDocument.create()
  pdf.setTitle('Packdee sales bill')
  const image=await pdf.embedPng(canvas.toDataURL('image/png'))
  const h=height/width*paperWidth
  const page=pdf.addPage([paperWidth,h])
  page.drawImage(image,{x:0,y:0,width:paperWidth,height:h})
  return pdf.save()
 }finally{canvas.width=0;canvas.height=0}
}
