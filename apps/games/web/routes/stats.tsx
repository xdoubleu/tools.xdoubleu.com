import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { BarList } from '@platform/components/BarList'
import { LinkTabs } from '@platform/components/LinkTabs'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { todayIn } from '@platform/lib/today'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { StatTile } from '@/components/ui/stat'
import { formatPercent } from '@/lib/format'
import { games } from '../app'
import { RateChart } from '../components/RateChart'
import { RecentGames } from '../components/RecentGames'
import { RefreshForm } from '../components/RefreshForm'
import { SearchForm } from '../components/SearchForm'
import { gamesApi } from '../lib/api.server'
import { changeList, loadFreshness } from '../lib/games.server'
import { address, modeTabs, readMode, type Mode } from '../lib/library'
import { readPeriod } from '../lib/period'

export async function loader(visit: LoaderFunctionArgs) {
  const params = new URL(visit.request.url).searchParams
  const timeZone = visitorTimeZone(visit.request)
  const mode = readMode(params)
  const period = readPeriod(params, todayIn(timeZone))
  const api = gamesApi(visit)
  const [library, recent, progress, freshness] = await Promise.all([
    api.GET('/games/library', { params: { query: { mode } } }),
    api.GET('/games/recent'),
    api.GET('/games/progress', { params: { query: period } }),
    loadFreshness(visit)
  ])
  return {
    mode,
    period,
    library: answered(visit, library),
    recent: answered(visit, recent),
    rates: answered(visit, progress),
    freshness,
    timeZone
  }
}

export const action = changeList

type Period = ReturnType<typeof readPeriod>
type PeriodFormProps = { mode: Mode; period: Period }

function PeriodForm({ mode, period }: PeriodFormProps) {
  return (
    <form action="/stats#progress" className="flex flex-wrap items-end gap-3">
      {mode !== 'all' && <Input type="hidden" name="mode" value={mode} readOnly />}
      <Field label="From" htmlFor="from">
        <Input id="from" type="date" name="from" defaultValue={period.from} required />
      </Field>
      <Field label="To" htmlFor="to">
        <Input id="to" type="date" name="to" defaultValue={period.to} required />
      </Field>
      <Button type="submit" variant="secondary">
        Show
      </Button>
    </form>
  )
}

export default function StatsPage() {
  const { mode, period, library, recent, rates, freshness, timeZone } =
    useLoaderData<typeof loader>()
  const { notStarted, inProgress, completed, distribution } = library
  const favourites = [...notStarted, ...inProgress, ...completed].filter((game) => game.favourite)
  const hrefOf = (to: Mode) => address('/stats', { mode: to, ...period })

  return (
    <AppFrame app={games} current="/stats">
      <title>Games stats</title>
      <PageHeader title="Stats" />
      <RefreshForm freshness={freshness} timeZone={timeZone} />
      <div className="space-y-8">
        <SearchForm />
        <section className="space-y-3">
          <LinkTabs aria-label="Play mode" tabs={modeTabs(hrefOf)} current={hrefOf(mode)} />
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            <StatTile label="Total backlog" value={notStarted.length + inProgress.length} />
            <StatTile label="Current rate" value={formatPercent(library.currentRate)} />
            <StatTile label="Real rate" value={formatPercent(library.realRate)} />
            <StatTile label="In progress" value={inProgress.length} />
            <StatTile label="Completed" value={completed.length} />
            <StatTile
              label="Favourites"
              value={favourites.length}
              href={address('/', { shelf: 'favourites', mode })}
            />
          </div>
        </section>
        <RecentGames games={recent} from={hrefOf(mode)} timeZone={timeZone} />
        <section className="space-y-3">
          <SectionHeading>Games by completion</SectionHeading>
          <BarList
            aria-label="Games by completion"
            kinds={['Games']}
            bars={distribution.map(({ label, games: count }, bucket) => ({
              label,
              values: [count],
              href: address(`/distribution/${bucket}`, { mode })
            }))}
          />
        </section>
        <section className="space-y-3">
          <SectionHeading id="progress">Average completion</SectionHeading>
          <PeriodForm mode={mode} period={period} />
          {rates.length > 0 ? (
            <RateChart rates={rates} />
          ) : (
            <EmptyState placement="inline">No progress in this period.</EmptyState>
          )}
        </section>
        <TimeZoneNote timeZone={timeZone} />
      </div>
    </AppFrame>
  )
}
