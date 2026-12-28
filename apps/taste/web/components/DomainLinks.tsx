import { ChoiceLinks } from '@platform/components/ChoiceLinks'
import { DOMAINS } from '../lib/format'
import { hrefWith } from '../lib/picks'

type DomainLinksProps = { path: string; params: string; domain?: string }

/** Narrows a page to books, games, and so on. */
export function DomainLinks({ path, params, domain = '' }: DomainLinksProps) {
  return (
    <ChoiceLinks
      aria-label="Domain"
      choices={[{ id: '', label: 'Everything' }, ...DOMAINS].map(({ id, label }) => ({
        href: hrefWith(path, params, { domain: id }),
        label,
        active: id === domain
      }))}
    />
  )
}
