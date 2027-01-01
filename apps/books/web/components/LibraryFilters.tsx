import type { FormEvent } from 'react'
import { useSubmit } from 'react-router'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import type { View } from '../lib/library'
import { Unfold } from './Unfold'

type Option = { value: string; label: string }

const options = (...pairs: [string, string][]): Option[] =>
  pairs.map(([value, label]) => ({ value, label }))

const OWNED = options(
  ['physical', 'Printed'],
  ['digital', 'Digital'],
  ['store', 'From the Kobo store'],
  ['none', 'Not owned']
)
const FORMATS = options(['epub', 'EPUB'], ['pdf', 'PDF'], ['kepub', 'KEPUB'])
const KOBO = options(['yes', 'Sent to the Kobo'], ['no', 'Not sent'])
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

interface ChoiceGroupProps {
  name: string
  label: string
  values: string[]
  choices: Option[]
}

const ChoiceGroup = ({ name, label, values, choices }: ChoiceGroupProps) => (
  <fieldset className="min-w-0 space-y-1">
    <legend className="text-sm text-subtle">{label}</legend>
    <div className="flex flex-wrap gap-x-2">
      {choices.map((choice, i) => (
        <Checkbox
          key={choice.value}
          id={`filter-${name}-${i}`}
          name={name}
          value={choice.value}
          label={choice.label}
          defaultChecked={values.includes(choice.value)}
        />
      ))}
    </div>
  </fieldset>
)

type LibraryFiltersProps = { view: View; tags: string[] }

/** What to show of a shelf, in what order, and how. */
export function LibraryFilters({ view, tags }: LibraryFiltersProps) {
  const { shelf, tag, owned, format, kobo, sort, desc, table } = view
  const submit = useSubmit()
  const chosen =
    [tag, owned, format, kobo].some((values) => values.length > 0) || sort !== '' || desc || table
  const tagged = tags.map((value) => ({ value, label: value }))

  function apply(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    void submit(event.currentTarget, { replace: true, preventScrollReset: true })
  }

  return (
    <Unfold title="Filter and sort" open={chosen}>
      <form
        action="/library"
        className="space-y-3"
        onChange={(event) => void submit(event.currentTarget, { preventScrollReset: true })}
        onSubmit={apply}
      >
        <Input type="hidden" name="shelf" value={shelf} readOnly />
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          {tags.length > 0 && <ChoiceGroup name="tag" label="Tag" values={tag} choices={tagged} />}
          <ChoiceGroup name="owned" label="Owned" values={owned} choices={OWNED} />
          <ChoiceGroup name="format" label="File" values={format} choices={FORMATS} />
          <ChoiceGroup name="kobo" label="Kobo" values={kobo} choices={KOBO} />
        </div>
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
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
