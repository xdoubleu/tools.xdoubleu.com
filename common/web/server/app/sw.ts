/// <reference lib="webworker" />
import {
  CacheFirst,
  CacheableResponsePlugin,
  ExpirationPlugin,
  NetworkFirst,
  Serwist,
  type PrecacheEntry,
  type SerwistGlobalConfig
} from 'serwist'

declare global {
  interface WorkerGlobalScope extends SerwistGlobalConfig {
    __SW_MANIFEST: (PrecacheEntry | string)[] | undefined
  }
}

declare const self: ServiceWorkerGlobalScope

const MONTH = 30 * 24 * 60 * 60

const serwist = new Serwist({
  precacheEntries: self.__SW_MANIFEST,
  skipWaiting: true,
  clientsClaim: true,
  navigationPreload: true,
  runtimeCaching: [
    {
      matcher: ({ request, url }) =>
        request.mode === 'navigate' &&
        url.origin === self.location.origin &&
        !['/sign-out', '/auth', '/healthz'].some((path) => url.pathname.startsWith(path)),
      handler: new NetworkFirst({
        cacheName: 'pages',
        networkTimeoutSeconds: 3,
        plugins: [
          new CacheableResponsePlugin({ statuses: [200] }),
          new ExpirationPlugin({ maxEntries: 100, maxAgeSeconds: MONTH })
        ]
      })
    },
    {
      matcher: /\/page-assets\/.*\.(?:js|css|svg|png|woff2?)$/,
      handler: new CacheFirst({
        cacheName: 'assets',
        plugins: [
          new CacheableResponsePlugin({ statuses: [200] }),
          new ExpirationPlugin({ maxEntries: 200, maxAgeSeconds: MONTH })
        ]
      })
    }
  ],
  fallbacks: {
    entries: [
      {
        url: '/offline.html',
        matcher: ({ request }) => request.mode === 'navigate'
      }
    ]
  }
})

serwist.addEventListeners()

function payloadOf(event: PushEvent) {
  if (!event.data) return { title: 'Notification', body: '' }
  try {
    const data: unknown = event.data.json()
    if (data && typeof data === 'object') return data as NotificationPayload
  } catch {
    // not JSON
  }
  return { title: 'Notification', body: event.data.text() }
}

interface NotificationPayload {
  title?: string
  body?: string
  icon?: string
  badge?: string
  tag?: string
  url?: string
}

self.addEventListener('push', (event: PushEvent) => {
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

self.addEventListener('notificationclick', (event: NotificationEvent) => {
  event.notification.close()
  const data: unknown = event.notification.data
  const url =
    data && typeof data === 'object' && 'url' in data && typeof data.url === 'string'
      ? data.url
      : '/'
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((clients) => {
      for (const client of clients) {
        if ('focus' in client) return (client as WindowClient).focus()
      }
      if (self.clients.openWindow) return self.clients.openWindow(url)
      return undefined
    })
  )
})

self.addEventListener('message', (event: ExtendableMessageEvent) => {
  if (!event.data || typeof event.data !== 'object' || !('type' in event.data)) return
  if (event.data.type !== 'clear-offline') return
  event.waitUntil(caches.keys().then((keys) => Promise.all(keys.map((key) => caches.delete(key)))))
})
