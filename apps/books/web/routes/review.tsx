import {
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { ChoiceLinks } from '@platform/components/ChoiceLinks'
import { answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import { PageLinks } from '../components/PageLinks'
import { Problem } from '../components/Problem'
import { SourceCards } from '../components/SourceCards'
import { afterForm, booksApi, problemWith } from '../lib/api.server'
import { address } from '../lib/library'

/** One book a page; what is dealt with leaves the list, so the next one takes its place. */
export async function loader(visit: LoaderFunctionArgs) {
  const asked = new URL(visit.request.url).searchParams
  const all = answered(visit, await booksApi(visit).GET('/books/catalog/proposals'))
  const missing = all.filter(({ sources }) => sources.length === 0)
  const onlyMissing = asked.get('show') === 'missing'
  const list = onlyMissing ? missing : all
  const wanted = Math.floor(Number(asked.get('page'))) || 1
  const page = Math.min(Math.max(1, wanted), Math.max(1, list.length))
  return {
    onlyMissing,
    counts: { all: all.length, missing: missing.length, shown: list.length },
    page,
    proposal: list.at(page - 1)
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const params = { path: { id: text(form, 'book') } }
  const body = { source: text(form, 'source') }
  const answer = await booksApi(visit).POST('/books/catalog/books/{id}/choice', { params, body })
  return afterForm(visit, form, problemWith(visit, answer))
}

type ChoiceFormProps = { book: string; source: string; label: string }

const ChoiceForm = ({ book, source, label }: ChoiceFormProps) => (
  <form method="post">
    <Input type="hidden" name="book" value={book} readOnly />
    <Input type="hidden" name="source" value={source} readOnly />
    <Button type="submit" variant={source ? 'secondary' : 'default'}>
      {label}
    </Button>
  </form>
)

const hrefOf = (onlyMissing: boolean, page: number) =>
  address('/admin/review', {
    show: onlyMissing ? 'missing' : '',
    page: page > 1 ? String(page) : ''
  })

export default function ReviewPage() {
  const { onlyMissing, counts, page, proposal } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  return (
    <AppFrame app={books} current="/settings">
      <title>Review what was found</title>
      <PageHeader
        breadcrumb={[{ label: 'Catalogue', href: '/admin' }, { label: 'Review' }]}
        title="Review what was found"
      />
      <Problem attempt={attempt} />
      <div className="space-y-4">
        <ChoiceLinks
          aria-label="Books"
          choices={[
            { href: hrefOf(false, 1), label: 'All', active: !onlyMissing, count: counts.all },
            {
              href: hrefOf(true, 1),
              label: 'Not found',
              active: onlyMissing,
              count: counts.missing
            }
          ]}
        />
        {proposal ? (
          <>
            <ChoiceForm book={proposal.book} source="" label="Keep ours" />
            <SourceCards
              proposal={proposal}
              apply={({ source }) => (
                <ChoiceForm book={proposal.book} source={source} label="Use this" />
              )}
            />
          </>
        ) : (
          <EmptyState>Nothing to review.</EmptyState>
        )}
        <PageLinks
          page={page}
          more={page < counts.shown}
          hrefOf={(to) => hrefOf(onlyMissing, to)}
        />
      </div>
    </AppFrame>
  )
}
