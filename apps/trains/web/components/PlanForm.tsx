import { useEffect, useRef, type FormEvent } from 'react'
import { useSubmit } from 'react-router'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Link } from '@/components/ui/link'
import { RadioGroup, RadioGroupButton } from '@/components/ui/radio-group'
import type { Schemas } from '../lib/api.server'
import { chosen, planHref, type End, type Search } from '../lib/plan'

type Side = 'from' | 'to'

const LABELS: Record<Side, string> = { from: 'From', to: 'To' }

interface StationFieldProps {
  side: Side
  end: End
  search: Search
}

function problem({ text, choices }: End): string | undefined {
  if (!text) return undefined
  if (choices === null) return 'The stations are not available right now. Try again in a minute.'
  if (choices.length === 0) return `No station found for “${text}”.`
  return choices.length > 1 ? 'Which one do you mean?' : undefined
}

/** A station by name, with every name to pick from, and the ones that match when it is unclear. */
function StationField({ side, end, search }: StationFieldProps) {
  const choices = end.choices ?? []
  const error = problem(end)
  return (
    <div className="space-y-2">
      <Field label={LABELS[side]} htmlFor={side} error={error}>
        <Input
          id={side}
          name={side}
          list="stations"
          defaultValue={chosen(end)?.name ?? end.text}
          placeholder="Station"
          autoComplete="off"
          aria-describedby={error && `${side}-error`}
          required
        />
      </Field>
      {end.text && choices.length > 1 && (
        <ul aria-label={`Stations for ${LABELS[side]}`} className="flex flex-wrap gap-2">
          {choices.map((station) => (
            <li key={station.id} className="min-w-0">
              <Button
                asChild
                variant="secondary"
                className="h-auto min-h-11 whitespace-normal py-2 text-left"
              >
                <Link href={planHref({ ...search, [side]: station.id })}>{station.name}</Link>
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

interface PlanFormProps {
  search: Search
  from: End
  to: End
  /** What the browser suggests while typing. */
  stations: Schemas['Station'][]
  /** The time to start from. */
  when: string
  whenError?: string
}

/** The search as a plain form, so the page's address holds all of it. */
export function PlanForm({ search, from, to, stations, when, whenError }: PlanFormProps) {
  const submit = useSubmit()
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)

  useEffect(() => () => clearTimeout(timer.current), [])

  function searchWhileTyping(event: FormEvent<HTMLFormElement>) {
    const form = event.currentTarget
    clearTimeout(timer.current)
    timer.current = setTimeout(() => {
      const data = new FormData(form)
      const origin = String(data.get('from') ?? '').trim()
      const destination = String(data.get('to') ?? '').trim()
      if (!origin || !destination) return
      void submit(form, { preventScrollReset: true, replace: true })
    }, 400)
  }

  return (
    <form action="/" className="space-y-4" onChange={searchWhileTyping}>
      <StationField side="from" end={from} search={search} />
      <StationField side="to" end={to} search={search} />
      <datalist id="stations">
        {stations.map(({ id, name }) => (
          <option key={id} value={name} />
        ))}
      </datalist>
      <RadioGroup
        name="by"
        defaultValue={search.arrive ? 'arrive' : 'depart'}
        aria-label="Time means"
        className="flex-row"
      >
        <RadioGroupButton value="depart" label="Depart at" className="has-checked:bg-hover" />
        <RadioGroupButton value="arrive" label="Arrive by" className="has-checked:bg-hover" />
      </RadioGroup>
      <Field label="Date and time" htmlFor="when" error={whenError}>
        <Input id="when" name="when" type="datetime-local" defaultValue={when} />
      </Field>
      <div className="flex flex-wrap gap-2">
        {/* The first button is the one Enter presses. */}
        <Button type="submit">Find trains</Button>
        <Button type="submit" variant="secondary" name="swap" value="yes" formNoValidate>
          Swap stations
        </Button>
      </div>
    </form>
  )
}
