const CAPSULE = 'capsule_616x353.jpg'
const SMALL_CAPSULE = 'capsule_231x87.jpg'
const HEADER = 'header.jpg'

// Steam hashes each asset separately, so a hashed capsule URL
// (…/<appid>/<hash>/capsule_616x353.jpg) can't be rewritten to its siblings;
// only unhashed ones (…/<appid>/capsule_616x353.jpg) can.
const HASHED_CAPSULE = /\/steam\/apps\/\d+\/[^/]+\/capsule_616x353\.jpg$/

/** The app's header image; the store's own when known, else derived for an
 * unhashed capsule. Empty when neither is available. */
export function headerFallback(imageUrl: string, headerUrl?: string): string {
  if (headerUrl) return headerUrl
  if (!imageUrl.includes(CAPSULE) || HASHED_CAPSULE.test(imageUrl)) return ''
  return imageUrl.replace('store_item_assets/steam/apps/', 'steam/apps/').replace(CAPSULE, HEADER)
}

/** The capsule's small variant as a srcset candidate list; empty when the
 * store's own small capsule isn't known and the shape can't be derived. */
export function capsuleSrcSet(imageUrl: string, smallCapsuleUrl?: string): string {
  if (!imageUrl.includes(CAPSULE)) return ''
  if (smallCapsuleUrl) return `${smallCapsuleUrl} 231w, ${imageUrl} 616w`
  if (HASHED_CAPSULE.test(imageUrl)) return ''
  return `${imageUrl.replace(CAPSULE, SMALL_CAPSULE)} 231w, ${imageUrl} 616w`
}
