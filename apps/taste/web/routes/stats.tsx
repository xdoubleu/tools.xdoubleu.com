import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { BarList } from '@platform/components/BarList'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { showDate } from '@platform/lib/times'
import { Badge } from '@/components/ui/badge'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { RankedList, StatTile, StatTileGrid } from '@/components/ui/stat'
import { EmptyState } from '@/components/ui/states'
import { monthLabel } from '@/lib/dates'
import { listHref } from '@/lib/listScope'
import { tasteOn } from '../app'
import { DomainLinks } from '../components/DomainLinks'
import { ListTabs } from '../components/ListTabs'
import { isShared, listQuery, tasteApi, type Schemas } from '../lib/api.server'
import { domainLabel, hitRateLabel, trackLabel } from '../lib/format'
import { readDomain } from '../lib/picks'

export async function loader(visit: LoaderFunctionArgs) {
  const { searchParams } = new URL(visit.request.url)
  const shared = isShared(visit)
  const params = { query: listQuery(shared) }
  const stats = await tasteApi(visit).GET('/taste/stats', { params })
  return {
    stats: answered(visit, stats),
    shared,
    domain: readDomain(searchParams),
    params: searchParams.toString(),
    timeZone: visitorTimeZone(visit.request)
  }
}

const ranked = (names: Schemas['Ranked'][]) =>
  names.map(({ name, liked, domains }) => ({
    key: name,
    label: name,
    value: liked,
    sub: domains.map((domain) => (
      <Badge key={domain} variant="secondary">
        {domainLabel(domain)}
      </Badge>
    ))
  }))

type TilesProps = { domains: Schemas['DomainStats'][]; timeZone: string }

function Tiles({ domains, timeZone }: TilesProps) {
  return (
    <StatTileGrid columns={3}>
      {domains.map(({ domain, consumed, liked, disliked, lastAt }) => (
        <StatTile
          key={domain}
          label={domainLabel(domain)}
          value={consumed}
          hint={[
            `${liked} liked`,
            `${disliked} disliked`,
            ...(lastAt ? [`last ${showDate(lastAt, timeZone)}`] : [])
          ].join(' · ')}
        />
      ))}
    </StatTileGrid>
  )
}

/** How much of a domain a month has, or of all of them. */
const countOf = (counts: Record<string, number>, domain?: string) =>
  domain ? (counts[domain] ?? 0) : Object.values(counts).reduce((sum, count) => sum + count, 0)

type FiguresProps = Omit<ReturnType<typeof useLoaderData<typeof loader>>, 'shared'>

function Figures({ stats, domain, params, timeZone }: FiguresProps) {
  const { domains, months, topTags, topCreators, hitRates } = stats
  if (domains.every(({ consumed }) => consumed === 0)) {
    return (
      <EmptyState>
        Nothing consumed yet. Finish a book, read an article, play a game, watch something or
        favourite a podcast to see it here.
      </EmptyState>
    )
  }
  return (
    <div className="space-y-8">
      <Tiles domains={domains} timeZone={timeZone} />
      <section className="space-y-3">
        <SectionHeading>Consumed per month</SectionHeading>
        <DomainLinks path="/stats" params={params} domain={domain} />
        <BarList
          aria-label="Consumed per month"
          kinds={['Items']}
          bars={months.map(({ month, counts }) => ({
            label: monthLabel(month),
            values: [countOf(counts, domain)]
          }))}
        />
        <p className="text-xs text-muted">
          Items without a date aren’t counted here. Months are those in Brussels.
        </p>
      </section>
      <div className="grid grid-cols-1 gap-6 sm:grid-cols-2">
        <RankedList title="Top tags" items={ranked(topTags)} empty="No liked tags yet." />
        <RankedList
          title="Top creators"
          items={ranked(topCreators)}
          empty="No liked creators yet."
        />
      </div>
      {hitRates.length > 0 && (
        <RankedList
          title="Recommendation hit rate"
          empty=""
          note="Hits out of the picks you marked hit or miss."
          items={hitRates.map(({ domain: of, track, hits, misses }) => ({
            key: `${of}:${track}`,
            label: `${domainLabel(of)} · ${trackLabel(track)}`,
            value: hitRateLabel(hits, misses)
          }))}
        />
      )}
      <TimeZoneNote timeZone={timeZone} />
    </div>
  )
}

export default function StatsPage() {
  const { shared, ...figures } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={tasteOn(shared)} current={listHref('/stats', shared)}>
      <title>Taste stats</title>
      <PageHeader title="Stats" />
      <ListTabs path="/stats" shared={shared} />
      <Figures {...figures} />
    </AppFrame>
  )
}
