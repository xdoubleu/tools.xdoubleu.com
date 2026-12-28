import { Artwork } from '@/components/ui/artwork'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import type { Schemas } from '../lib/api.server'
import { domainLabel, hostLabel, trackLabel } from '../lib/format'
import { PickForms } from './PickForms'

const MOST_SOURCES = 3

type OutLinkProps = { href: string; label: string }

function OutLink({ href, label }: OutLinkProps) {
  return (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      className="inline-flex min-h-11 min-w-11 items-center break-all underline"
    >
      {label}
    </a>
  )
}

type PickCardProps = {
  pick: Schemas['Pick']
  /** Whether to say which track it came from, where the page mixes them. */
  withTrack: boolean
}

/** Something the visitor may like, and why. */
export function PickCard({ pick, withTrack }: PickCardProps) {
  const { title, domain, creator, year, url, why, sources } = pick
  const meta = [domainLabel(domain), withTrack && trackLabel(pick.track), creator, year]
  return (
    <Card variant="inset">
      <div className="flex items-start gap-3">
        <Artwork src={pick.imageUrl} title={title} size="square" />
        <div className="min-w-0 flex-1">
          <p className="break-words font-medium">{title}</p>
          <p className="break-words text-xs text-muted">{meta.filter(Boolean).join(' · ')}</p>
          {pick.onMyServices && (
            <Badge variant="success" className="mt-1">
              On your services
            </Badge>
          )}
          <p className="mt-1 break-words text-sm text-subtle">{why}</p>
          <div className="flex flex-wrap gap-x-4 text-sm">
            {url && <OutLink href={url} label="Open" />}
            {sources.slice(0, MOST_SOURCES).map((source, i) => (
              <OutLink
                key={`${i}:${source.url}`}
                href={source.url}
                label={`via ${hostLabel(source.url)}`}
              />
            ))}
          </div>
        </div>
      </div>
      <PickForms pick={pick} />
    </Card>
  )
}
