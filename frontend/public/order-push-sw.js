/* Notification-only service worker: never cache authenticated pages or requests. */
self.addEventListener('install', event => event.waitUntil(self.skipWaiting()))
self.addEventListener('activate', event => event.waitUntil(self.clients.claim()))
self.addEventListener('push', event => {
 let data={};try {data=event.data?.json()||{}}catch{}
 const tag=typeof data.tag==='string'&&/^order-[a-f0-9-]{36}$/i.test(data.tag)?data.tag:'packdee-order'
 event.waitUntil(self.registration.showNotification('Packdee · ອໍເດີໃໝ່',{
  body:'ມີ Order ໃໝ່ໃນລະບົບ',tag,icon:'/icons/packdee-192.png',badge:'/icons/packdee-192.png',data:{url:'/orders'}
 }))
})
self.addEventListener('notificationclick', event => {
 event.notification.close()
 event.waitUntil((async()=>{
  const url=new URL('/orders',self.location.origin).href
  for(const client of await self.clients.matchAll({type:'window',includeUncontrolled:true})){
   if(client.url===url){await client.focus();return}
  }
  await self.clients.openWindow(url)
 })())
})
