const CAPSULE = 'capsule_616x353.jpg'

/** The app's header image, which exists for apps that have no capsule. */
export function headerFallback(imageUrl: string): string {
  return imageUrl.includes(CAPSULE)
    ? imageUrl
        .replace('store_item_assets/steam/apps/', 'steam/apps/')
        .replace(CAPSULE, 'header.jpg')
    : ''
}

const SMALL_CAPSULE = 'capsule_231x87.jpg'

/** The capsule's small variant as a srcset candidate list; empty for other URLs. */
export function capsuleSrcSet(imageUrl: string): string {
  return imageUrl.includes(CAPSULE)
    ? `${imageUrl.replace(CAPSULE, SMALL_CAPSULE)} 231w, ${imageUrl} 616w`
    : ''
}
