export interface PublicProductDetails {
  title:string
  priceText:string
  description:string
  imageUrl?:string
}
export interface ProductShareState {
  active:boolean
  canPublish:boolean
  candidateImage?:string
  token?:string
  details?:PublicProductDetails & {expiresAt:string}
}
