import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { todayIn } from '@platform/lib/today'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import { FinishesChart } from '../components/FinishesChart'
import { booksApi, loadLibrary } from '../lib/api.server'
import { allBooks } from '../lib/library'
import { finishesIn } from '../lib/progress'

/** The day in the address, if there is one. */
function dayIn(params: URLSearchParams, key: string): string | undefined {
  const day = params.get(key) ?? ''
  return /^\d{4}-\d{2}-\d{2}$/.test(day) ? day : undefined
}

export async function loader(visit: LoaderFunctionArgs) {
  const asked = new URL(visit.request.url).searchParams
  const today = todayIn(visitorTimeZone(visit.request))
  const params = { query: { from: dayIn(asked, 'from'), to: dayIn(asked, 'to') } }
  const [library, progress] = await Promise.all([
    loadLibrary(visit),
    booksApi(visit).GET('/books/progress', { params })
  ])
  const { from, to, days } = answered(visit, progress)
  return {
    today,
    from,
    to,
    thisYear: finishesIn(today.slice(0, 4), allBooks(library)),
    points: days.map(({ day, total }) => ({ day, total: Number(total) }))
  }
}

export default function StatsPage() {
  const { today, from, to, thisYear, points } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={books} current="/stats">
      <title>Stats</title>
      <PageHeader title="Stats" />
      <section className="mb-8 space-y-3">
        <SectionHeading>Finished this year</SectionHeading>
        {thisYear.length > 0 ? (
          <FinishesChart points={thisYear} from={`${today.slice(0, 4)}-01-01`} to={today} />
        ) : (
          <EmptyState placement="inline">No book finished this year yet.</EmptyState>
        )}
      </section>
      <section className="space-y-3">
        <SectionHeading>All books finished</SectionHeading>
        <form className="flex flex-wrap items-end gap-2">
          <Field label="From" htmlFor="from">
            <Input id="from" name="from" type="date" defaultValue={from} />
          </Field>
          <Field label="To" htmlFor="to">
            <Input id="to" name="to" type="date" defaultValue={to} />
          </Field>
          <Button type="submit" variant="secondary">
            Show
          </Button>
        </form>
        {points.length > 0 ? (
          <FinishesChart points={points} from={from} to={to} />
        ) : (
          <EmptyState placement="inline">No books finished in this time.</EmptyState>
        )}
      </section>
    </AppFrame>
  )
}
