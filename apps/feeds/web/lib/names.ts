import { feedLabel } from './feedLabel'

type Named = { title: string; url?: string }

export const nameOf = ({ title, url = '' }: Named) => feedLabel({ title, url })

/** The name of an item's feed, which may just have been removed. */
export const nameIn = (names: Partial<Record<string, string>>, feed: string) =>
  names[feed] ?? 'Unknown feed'
