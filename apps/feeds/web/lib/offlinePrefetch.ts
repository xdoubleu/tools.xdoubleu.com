// Keeps the articles of the stream on this device so they can be read on a bad connection.
// Each page is kept under its own address and under the `?opened` link the stream uses.
export async function prefetchArticles(ids: string[]) {
  if (navigator.onLine === false) return
  if (typeof caches === 'undefined' || typeof fetch !== 'function') return
  const urls = [...new Set(ids.map((id) => `/${id}`))].slice(0, 100)
  if (urls.length === 0) return
  let cache: Cache
  try {
    cache = await caches.open('pages')
  } catch {
    // No cache storage; reading online still works.
    return
  }
  let next = 0
  async function warm() {
    while (next < urls.length) {
      const url = urls[next++]
      const opened = `${url}?opened`
      try {
        const hits = await Promise.all([cache.match(url), cache.match(opened)])
        if (hits[0] && hits[1]) continue
        const answer = await fetch(url)
        if (!answer.ok) continue
        if (answer.url) {
          const final = new URL(answer.url)
          if (final.origin !== location.origin || final.pathname !== url) continue
        }
        const copy = answer.clone()
        await Promise.all([cache.put(url, answer), cache.put(opened, copy)])
      } catch {
        // Offline or storage full; keep going with the rest.
      }
    }
  }
  await Promise.all([warm(), warm(), warm()])
}
