import {
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { todayIn } from '@platform/lib/today'
import { Button } from '@/components/ui/button'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { StatTile, StatTileGrid } from '@/components/ui/stat'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import { BookItem } from '../components/BookItem'
import { CompleteForm } from '../components/CompleteForm'
import { Problem } from '../components/Problem'
import { ProgressForm } from '../components/ProgressForm'
import { SearchForm } from '../components/SearchForm'
import { afterForm, loadLibrary } from '../lib/api.server'
import { changeBook } from '../lib/changes.server'
import { allBooks, onShelf } from '../lib/library'
import { finishesIn } from '../lib/progress'
import { readerFormats } from '../lib/readerSettings'

export async function loader(visit: LoaderFunctionArgs) {
  const library = await loadLibrary(visit)
  const all = allBooks(library)
  const year = todayIn(visitorTimeZone(visit.request)).slice(0, 4)
  return {
    reading: library.reading,
    counts: {
      all: all.length,
      wanted: all.filter(onShelf('to-read')).length,
      read: all.filter(onShelf('read')).length,
      thisYear: finishesIn(year, all).at(-1)?.total ?? 0
    }
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  return afterForm(visit, form, await changeBook(visit, form))
}

export default function HomePage() {
  const { reading, counts } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  return (
    <AppFrame app={books} current="/">
      <title>Books</title>
      <PageHeader title="Reading" />
      <Problem attempt={attempt} />
      <SearchForm action="/library" label="Search books" />
      <section className="mb-6 space-y-3">
        <SectionHeading>Currently reading</SectionHeading>
        {reading.length === 0 && (
          <EmptyState placement="inline">You’re not reading a book now.</EmptyState>
        )}
        <CollectionGrid columns={2}>
          {reading.map((entry) => (
            <div key={entry.id} id={`book-${entry.id}`} className="scroll-mt-4">
              <BookItem
                entry={entry}
                details={
                  <>
                    <ProgressForm entry={entry} anchor={`book-${entry.id}`} />
                    <CompleteForm entry={entry} />
                    {readerFormats(entry.formats).length > 0 && (
                      <Button asChild className="w-full">
                        <a href={`/${entry.id}/read`}>Continue reading</a>
                      </Button>
                    )}
                  </>
                }
              />
            </div>
          ))}
        </CollectionGrid>
      </section>
      <StatTileGrid>
        <StatTile label="All books" value={counts.all} href="/library" />
        <StatTile label="Want to read" value={counts.wanted} href="/library?shelf=to-read" />
        <StatTile label="Read" value={counts.read} href="/library?shelf=read" />
        <StatTile label="Finished this year" value={counts.thisYear} href="/stats" />
      </StatTileGrid>
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
