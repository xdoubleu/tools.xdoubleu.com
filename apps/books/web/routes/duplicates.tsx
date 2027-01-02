import {
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { Select } from '@/components/ui/select'
import { EmptyState } from '@/components/ui/states'
import { books } from '../app'
import { BookItem } from '../components/BookItem'
import { Problem } from '../components/Problem'
import { Unfold } from '../components/Unfold'
import { afterForm, booksApi, problemWith, refuse, type Schemas } from '../lib/api.server'
import { choicesIn, conflictsIn, mergeOf, type Conflict } from '../lib/merge'

type Group = Schemas['Duplicate']

const load = async (visit: LoaderFunctionArgs) =>
  answered(visit, await booksApi(visit).GET('/books/catalog/duplicates'))

export async function loader(visit: LoaderFunctionArgs) {
  const groups = await load(visit)
  return { groups: groups.map((group) => ({ ...group, conflicts: conflictsIn(group.books) })) }
}

const send = async (visit: ActionFunctionArgs, body: Schemas['MergeBody']) =>
  problemWith(visit, await booksApi(visit).POST('/books/catalog/merges', { body }))

/** One after the other: a book can be in two groups. Stops at what can't be merged. */
async function mergeAll(visit: ActionFunctionArgs, groups: Group[]) {
  const gone = new Set<string>()
  for (const group of groups) {
    const left = group.books.filter(({ book }) => !gone.has(book.id))
    if (left.length < 2) continue
    const merge = mergeOf(left, left[0])
    const problem = await send(visit, merge)
    if (problem) return `“${left[0].book.title}” could not be merged: ${problem}`
    for (const id of merge.losers) gone.add(id)
  }
  return undefined
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const groups = await load(visit)
  if (text(form, 'intent') === 'all') {
    return afterForm(visit, form, await mergeAll(visit, groups))
  }
  const id = text(form, 'winner')
  const others = text(form, 'group')
  const group = groups.find((one) => keyOf(one) === others)
  const winner = group?.books.find(({ book }) => book.id === id)
  if (!group || !winner) return refuse(409)
  const merge = mergeOf(
    group.books,
    winner,
    choicesIn((field) => text(form, field))
  )
  return afterForm(visit, form, await send(visit, merge))
}

/** Names a group by what is in it, so that a form never merges what it didn't show. */
const keyOf = (group: Group) => group.books.map(({ book }) => book.id).join(' ')

type ChoiceProps = { conflict: Conflict; group: string }

/** For a field that differs: what the kept book says, or what another says. */
const Choice = ({ conflict: { id, label, values }, group }: ChoiceProps) => (
  <Field label={label} htmlFor={`${id}-${group}`}>
    <Select id={`${id}-${group}`} name={id} defaultValue="">
      <option value="">{id === 'status' ? 'The furthest one' : 'As the kept book'}</option>
      {values.map(({ book, text: value }, i) => (
        <option key={book} value={book}>{`Book ${i + 1}: ${value}`}</option>
      ))}
    </Select>
  </Field>
)

type GroupCardProps = { group: Group; conflicts: Conflict[]; place: string }

function GroupCard({ group, conflicts, place }: GroupCardProps) {
  return (
    <Card className="space-y-4">
      <SectionHeading>
        {group.reason === 'isbn13' ? 'Same ISBN' : 'Same title and author'}
      </SectionHeading>
      <ol className="grid grid-cols-1 gap-3 sm:grid-cols-2">
        {group.books.map((entry) => (
          <li key={entry.id}>
            <BookItem entry={entry} allowFavourite={false} />
          </li>
        ))}
      </ol>
      <form method="post" className="space-y-3">
        <Input type="hidden" name="group" value={keyOf(group)} readOnly />
        <Field label="Keep" htmlFor={`winner-${place}`}>
          <Select id={`winner-${place}`} name="winner">
            {group.books.map(({ book }, i) => (
              <option key={book.id} value={book.id}>{`Book ${i + 1}: ${book.title}`}</option>
            ))}
          </Select>
        </Field>
        {conflicts.length > 0 && (
          <Unfold title={`Choose what is right (${conflicts.length} differ)`}>
            {conflicts.map((conflict) => (
              <Choice key={conflict.id} conflict={conflict} group={place} />
            ))}
          </Unfold>
        )}
        <Button type="submit">Merge</Button>
      </form>
    </Card>
  )
}

export default function DuplicatesPage() {
  const { groups } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  return (
    <AppFrame app={books} current="/settings">
      <title>Duplicates</title>
      <PageHeader
        breadcrumb={[{ label: 'Catalogue', href: '/admin' }, { label: 'Duplicates' }]}
        title="Duplicates"
      />
      <Problem attempt={attempt} />
      {groups.length === 0 && <EmptyState>No duplicates.</EmptyState>}
      <div className="space-y-6">
        {groups.length > 1 && (
          <Unfold title={`Merge all ${groups.length}…`}>
            <form method="post" className="space-y-2">
              <p className="text-sm text-muted">
                Keeps the first book of each and its details. This can’t be undone.
              </p>
              <Button type="submit" name="intent" value="all" variant="destructive">
                Merge all
              </Button>
            </form>
          </Unfold>
        )}
        {groups.map(({ conflicts, ...group }, i) => (
          <GroupCard key={keyOf(group)} group={group} conflicts={conflicts} place={String(i)} />
        ))}
      </div>
    </AppFrame>
  )
}
