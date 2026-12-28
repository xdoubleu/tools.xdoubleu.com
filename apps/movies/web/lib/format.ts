export const STATUSES = ['want', 'watching', 'watched', 'dropped'] as const
export type Status = (typeof STATUSES)[number]

/** Status tab for watched series with a new season; not a stored status. */
export const NEW_SEASONS = 'new'

export const STATUS_LABELS: Record<Status, string> = {
  want: 'Want',
  watching: 'Watching',
  watched: 'Watched',
  dropped: 'Dropped'
}

export function statusLabel(status: string): string {
  return (STATUS_LABELS as Record<string, string>)[status] ?? status
}

export function mediaTypeLabel(mediaType: string): string {
  return mediaType === 'series' ? 'Series' : 'Movie'
}

/** A provider logo on TMDB's CDN. */
export function logoUrl(logoPath: string): string {
  return posterUrl(logoPath, 'w92')
}

/** TMDB poster URL at a fixed width; empty when the title has none. */
export function posterUrl(posterPath: string, width: 'w92' | 'w185' | 'w342' = 'w185'): string {
  return posterPath ? `https://image.tmdb.org/t/p/${width}${posterPath}` : ''
}

/** Whether a YYYY-MM-DD release date lies after `today`; "" never does. */
export function isUnreleased(releaseDate: string, today: string): boolean {
  return releaseDate > today
}

/** "1999", "Releases 2027-05-01", or "" when TMDB has no date. */
export function releaseLabel(releaseDate: string, today: string): string {
  return isUnreleased(releaseDate, today) ? `Releases ${releaseDate}` : releaseDate.slice(0, 4)
}
