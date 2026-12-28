import { Card } from '@/components/ui/card'
import { SectionHeading } from '@/components/ui/section-heading'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow
} from '@/components/ui/table'
import type { Schemas } from '../lib/api.server'
import { sourceLabel } from '../lib/sources'

type Count = { label: string; count: number; href?: string }
type CountsProps = { counts: Count[] }

const Counts = ({ counts }: CountsProps) => (
  <dl className="space-y-1 text-sm">
    {counts.map(({ label, count, href }) => (
      <div key={label} className="flex items-center justify-between gap-2">
        <dt>{label}</dt>
        <dd className="tabular-nums">
          {href && count > 0 ? <CountLink href={href} count={count} /> : count}
        </dd>
      </div>
    ))}
  </dl>
)

type CountLinkProps = { href: string; count: number }

const CountLink = ({ href, count }: CountLinkProps) => (
  <a href={href} className="inline-flex min-h-11 min-w-11 items-center justify-end underline">
    {count}
  </a>
)

type SourceCountsProps = { stats: Schemas['Stats'] }

/** How much the other sites know of the catalogue. */
export function SourceCounts({ stats }: SourceCountsProps) {
  const { sources, series } = stats
  return (
    <div className="space-y-4">
      <Table>
        <TableHeader>
          <TableRow>
            {['Site', 'Knows', 'Misses', 'Only here'].map((name) => (
              <TableHead key={name}>{name}</TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {sources.map(({ source, found, missed, unique }) => (
            <TableRow key={source}>
              <TableCell>{sourceLabel(source)}</TableCell>
              <TableCell className="tabular-nums">{found}</TableCell>
              <TableCell className="tabular-nums">{missed}</TableCell>
              <TableCell className="tabular-nums">
                {unique > 0 ? (
                  <CountLink href={`/admin/books?source=${source}`} count={unique} />
                ) : (
                  unique
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Card>
        <Counts
          counts={[
            { label: 'Books in the catalogue', count: stats.books },
            {
              label: 'Known by all sites',
              count: stats.both,
              href: `/admin/books?${sources.map(({ source }) => `source=${source}`).join('&')}`
            },
            { label: 'Known by no site', count: stats.nowhere },
            { label: 'Missed by all sites that were asked', count: stats.missedBoth },
            { label: 'Never looked up', count: stats.unscanned }
          ]}
        />
      </Card>
      <SectionHeading>Series of your books: Wikidata next to Hardcover</SectionHeading>
      <Card>
        <Counts
          counts={[
            { label: 'The same', count: series.agree },
            { label: 'Different', count: series.disagree },
            { label: 'Only on Hardcover', count: series.hardcoverOnly },
            { label: 'Only on Wikidata', count: series.wikidataOnly },
            { label: 'Not looked up on Wikidata yet', count: series.unchecked }
          ]}
        />
      </Card>
    </div>
  )
}
