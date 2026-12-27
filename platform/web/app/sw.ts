// These pages don't work offline yet. A browser that knew the old ones on this
// address still has their offline script, and asks here for its successor: one
// that clears what was kept and removes itself.
const script = `self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', (event) =>
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.map((key) => caches.delete(key))))
      .then(() => self.registration.unregister())
  )
)
`

export function loader() {
  return new Response(script, {
    headers: { 'Content-Type': 'text/javascript', 'Cache-Control': 'no-cache' }
  })
}
