import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { LIST_FIELD, SORTS, STATUS_CHOICES, TYPES, type Filter } from '../lib/backlog'

type Choice = { value: string; label: string }

interface ChoiceSelectProps {
  name: string
  label: string
  choices: readonly Choice[]
  value: string
}

function ChoiceSelect({ name, label, choices, value }: ChoiceSelectProps) {
  return (
    <Select name={name} aria-label={label} defaultValue={value} className="w-auto pr-9">
      {choices.map((choice) => (
        <option key={choice.value} value={choice.value}>
          {choice.label}
        </option>
      ))}
    </Select>
  )
}

type BacklogFiltersProps = { filter: Filter; shared: boolean }

/** Searches, narrows and sorts the list. */
export function BacklogFilters({ filter, shared }: BacklogFiltersProps) {
  return (
    <form action="/" role="search" className="mb-4 flex flex-wrap items-center gap-2">
      {shared && <Input type="hidden" {...LIST_FIELD} readOnly />}
      <Input
        type="search"
        name="q"
        aria-label="Search titles"
        placeholder="Search titles…"
        defaultValue={filter.search}
      />
      <ChoiceSelect name="type" label="Type" choices={TYPES} value={filter.type} />
      <ChoiceSelect name="status" label="Status" choices={STATUS_CHOICES} value={filter.status} />
      <ChoiceSelect name="sort" label="Sort" choices={SORTS} value={filter.sort} />
      <Checkbox
        id="services"
        name="services"
        label="On my services"
        defaultChecked={filter.onMyServices}
      />
      <Button type="submit" variant="secondary">
        Show
      </Button>
    </form>
  )
}
