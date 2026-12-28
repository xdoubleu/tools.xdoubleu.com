import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import type { Kind } from '../lib/newFeed'

export type Typed = Partial<Record<string, string>>

const PLACEHOLDERS = { rss: 'https://example.com/feed.xml', site: 'https://example.com/blog' }

type NewFeedFieldsProps = { kind: Kind; typed: Typed }

/** What has to be known of a new feed, with what was typed before. */
export function NewFeedFields({ kind, typed }: NewFeedFieldsProps) {
  if (kind === 'email') {
    return (
      <Field label="Newsletter name (optional)" htmlFor="title">
        <Input id="title" name="title" maxLength={500} defaultValue={typed.title} />
      </Field>
    )
  }
  if (kind === 'arxiv') {
    return (
      <>
        <Field label="arXiv categories" htmlFor="categories" hint="Such as cs.AI, cs.LG">
          <Input id="categories" name="categories" required defaultValue={typed.categories} />
        </Field>
        <Field label="Keywords (optional)" htmlFor="keywords" hint="Such as agents, tool use">
          <Input id="keywords" name="keywords" defaultValue={typed.keywords} />
        </Field>
        <Field label="Author (optional)" htmlFor="author">
          <Input id="author" name="author" defaultValue={typed.author} />
        </Field>
      </>
    )
  }
  return (
    <Field label="Address" htmlFor="url">
      <Input
        id="url"
        name="url"
        type="url"
        required
        maxLength={2000}
        placeholder={PLACEHOLDERS[kind]}
        defaultValue={typed.url}
      />
    </Field>
  )
}
