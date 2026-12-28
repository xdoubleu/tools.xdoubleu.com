import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import type { View } from '../lib/library'
import { Unfold } from './Unfold'

type Option = { value: string; label: string }

const options = (...pairs: [string, string][]): Option[] =>
  pairs.map(([value, label]) => ({ value, label }))

const OWNED = options(
  ['', 'All books'],
  ['physical', 'Printed'],
  ['digital', 'Digital'],
  ['store', 'From the Kobo store'],
  ['none', 'Not owned']
)
const FORMATS = options(['', 'Any'], ['epub', 'EPUB'], ['pdf', 'PDF'], ['kepub', 'KEPUB'])
const KOBO = options(['', 'All'], ['yes', 'Sent to the Kobo'], ['no', 'Not sent'])
const SORTS = options(
  ['', 'By shelf'],
  ['title', 'Title'],
  ['author', 'Author'],
  ['pages', 'Pages'],
  ['rating', 'Rating'],
  ['shelf', 'Shelf name'],
  ['added', 'Date added'],
  ['read', 'Date read']
)
const ORDERS = options(['', 'Up'], ['desc', 'Down'])
const LOOKS = options(['', 'Cards'], ['table', 'Table'])

interface ChoiceProps {
  name: string
  label: string
  value: string
  choices: Option[]
}

const Choice = ({ name, label, value, choices }: ChoiceProps) => (
  <Field label={label} htmlFor={`filter-${name}`}>
    <Select id={`filter-${name}`} name={name} defaultValue={value}>
      {choices.map((choice) => (
        <option key={choice.value} value={choice.value}>
          {choice.label}
        </option>
      ))}
    </Select>
  </Field>
)

type LibraryFiltersProps = { view: View; tags: string[] }

/** What to show of a shelf, in what order, and how. */
export function LibraryFilters({ view, tags }: LibraryFiltersProps) {
  const { shelf, tag, owned, format, kobo, sort, desc, table } = view
  const chosen = [tag, owned, format, kobo, sort].some((value) => value !== '')
  const tagged = [{ value: '', label: 'Any' }, ...tags.map((one) => ({ value: one, label: one }))]
  return (
    <Unfold title="Filter and sort" open={chosen}>
      <form action="/library" className="space-y-3">
        <Input type="hidden" name="shelf" value={shelf} readOnly />
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          <Choice name="tag" label="Tag" value={tag} choices={tagged} />
          <Choice name="owned" label="Owned" value={owned} choices={OWNED} />
          <Choice name="format" label="File" value={format} choices={FORMATS} />
          <Choice name="kobo" label="Kobo" value={kobo} choices={KOBO} />
          <Choice name="sort" label="Sort by" value={sort} choices={SORTS} />
          <Choice name="order" label="Order" value={desc ? 'desc' : ''} choices={ORDERS} />
          <Choice name="as" label="Show as" value={table ? 'table' : ''} choices={LOOKS} />
        </div>
        <div className="flex gap-2">
          <Button type="submit" variant="secondary">
            Show
          </Button>
          {chosen && (
            <Button asChild variant="ghost">
              <a href="/library">Clear</a>
            </Button>
          )}
        </div>
      </form>
    </Unfold>
  )
}
