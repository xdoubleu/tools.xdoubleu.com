import { text } from '@platform/lib/forms'
import { buildArxivFeed } from './arxivQuery'

/** What can be followed, and what the page says about it. */
export const KINDS = {
  rss: { label: 'RSS feed', hint: 'The address of an RSS or Atom feed.' },
  email: {
    label: 'Email newsletter',
    hint: 'You get an address to subscribe to the newsletter with.'
  },
  site: {
    label: 'No RSS feed',
    hint: 'Looks for links to posts on the page. It may miss some on unusual layouts.'
  },
  arxiv: {
    label: 'arXiv papers',
    hint: 'New papers in any of the categories, matching every keyword in the title or abstract. Only the 20 newest matches are checked each hour, so keep searches narrow.'
  }
}

export type Kind = keyof typeof KINDS

export const KIND_ORDER = ['rss', 'email', 'site', 'arxiv'] as const

export const kindOf = (value: string | null): Kind =>
  KIND_ORDER.find((kind) => kind === value) ?? 'rss'

type NewFeed = { kind: 'rss' | 'email' | 'site'; url?: string; title?: string }

/** The feed a form asks for; none when its arXiv categories aren't right. */
export function newFeed(kind: Kind, form: FormData): NewFeed | null {
  if (kind === 'email') return { kind, title: text(form, 'title') }
  if (kind !== 'arxiv') return { kind, url: text(form, 'url') }
  const feed = buildArxivFeed({
    categories: text(form, 'categories'),
    keywords: text(form, 'keywords'),
    author: text(form, 'author')
  })
  return feed && { kind: 'rss', ...feed }
}

const PROBLEMS: Partial<Record<number, string>> = {
  409: 'You already follow this feed.',
  422: 'That address did not work. Check it and try again.',
  503: 'Email newsletters are not set up on this server.'
}

/** Why the API didn't add it, if the visitor can do something about that. */
export const problemOf = (status: number) => PROBLEMS[status]
