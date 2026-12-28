import { BookOpen, Newspaper } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { SectionHeading } from '@/components/ui/section-heading'
import type { Schemas } from '../lib/api.server'

interface ResourceProps {
  resource: Schemas['Resource']
  links: Schemas['Links']
}

/** What to say of a link whose title nobody gave. */
function missing({ resource, links }: ResourceProps): string | undefined {
  if (resource.linkedBookId && !resource.linkedBook) {
    return links.books
      ? 'The linked book is no longer there'
      : 'A linked book. Books can’t be reached from here.'
  }
  if (resource.linkedFeedItemId && !resource.linkedFeedItem) {
    return links.feeds
      ? 'The linked article is no longer there'
      : 'A linked article. Feeds can’t be reached from here.'
  }
  return undefined
}

function Resource(props: ResourceProps) {
  const { text, linkedBook, linkedFeedItem } = props.resource
  const gone = missing(props)
  const read =
    linkedBook && linkedBook.progressPercent > 0 ? `, ${linkedBook.progressPercent}%` : ''
  return (
    <li className="flex flex-col items-start gap-1">
      {text && <span className="min-w-0 break-words">{text}</span>}
      {linkedBook && (
        <Badge className="max-w-full gap-1.5 break-words">
          <BookOpen aria-hidden className="size-3 shrink-0" />
          {`${linkedBook.title} — ${linkedBook.status.replaceAll('_', ' ')}${read}`}
        </Badge>
      )}
      {linkedFeedItem && (
        <Badge className="max-w-full gap-1.5 break-words">
          <Newspaper aria-hidden className="size-3 shrink-0" />
          {`${linkedFeedItem.title} — ${linkedFeedItem.read ? 'read' : 'unread'}`}
        </Badge>
      )}
      {gone && <span className="text-sm italic text-muted">{gone}</span>}
    </li>
  )
}

interface LinkedResourcesProps {
  resources: Schemas['Resource'][]
  links: Schemas['Links']
}

export function LinkedResources({ resources, links }: LinkedResourcesProps) {
  if (!resources.length) return null
  return (
    <section>
      <SectionHeading className="mb-3">Resources</SectionHeading>
      <ul className="space-y-2">
        {resources.map((resource, i) => (
          <Resource key={i} resource={resource} links={links} />
        ))}
      </ul>
    </section>
  )
}
