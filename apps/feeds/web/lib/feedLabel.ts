type FeedName = { title?: string; url?: string }

// feedLabel names a feed: its title, else its URL; email feeds have neither.
export function feedLabel(feed: FeedName): string {
  return feed.title || feed.url || 'Email newsletter'
}
