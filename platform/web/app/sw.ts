// The service worker of the apps: Web Push notifications, and clearing what the
// old offline pages left on this address. It does not intercept fetches, so
// pages stay server-rendered and work without JavaScript.
const script = `self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', (event) =>
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.map((key) => caches.delete(key))))
      .then(() => self.clients.claim())
  )
)

function payloadOf(event) {
  if (!event.data) return { title: 'Notification', body: '' }
  try {
    const data = event.data.json()
    if (data && typeof data === 'object') return data
  } catch (error) {}
  return { title: 'Notification', body: event.data.text() }
}

self.addEventListener('push', (event) => {
  const data = payloadOf(event)
  event.waitUntil(
    self.registration.showNotification(data.title || 'Notification', {
      body: data.body || '',
      icon: data.icon || '/icon.svg',
      badge: data.badge || undefined,
      tag: data.tag || undefined,
      data: { url: data.url || '/' }
    })
  )
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const url = (event.notification.data && event.notification.data.url) || '/'
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((clients) => {
      for (const client of clients) {
        if ('focus' in client) return client.focus()
      }
      if (self.clients.openWindow) return self.clients.openWindow(url)
      return undefined
    })
  )
})
`

export function loader() {
  return new Response(script, {
    headers: { 'Content-Type': 'text/javascript', 'Cache-Control': 'no-cache' }
  })
}
