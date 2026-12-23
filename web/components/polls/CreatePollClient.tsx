import { useRef, useState, type FormEvent } from 'react'
import { useRouter } from '@/hooks/navigation'
import { useAsyncAction } from '@/hooks/useAsyncAction'
import { useCreatePoll } from '@/hooks/usePolls'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { RemoveButton } from '@/components/ui/remove-button'
import { deadlineInstant } from '@/lib/polls/deadline'

interface OptionDraft {
  key: number
  value: string
}

const MAX_OPTIONS = 40

type OptionInstantsValue = { instants: string[] }

type OptionInstantsError = { error: string }

/** The distinct, non-empty options as RFC 3339 instants, or an error to show. */
export function optionInstants(values: string[]): OptionInstantsValue | OptionInstantsError {
  const filled = values.filter((v) => v !== '')
  if (filled.length === 0) return { error: 'Add at least one date and time.' }
  const instants = filled.map((v) => new Date(v).toISOString())
  if (new Set(instants).size !== instants.length) return { error: 'Each option must be different.' }
  return { instants }
}

export default function CreatePollClient() {
  const router = useRouter()
  const createPoll = useCreatePoll()
  const { run, pending, error } = useAsyncAction()
  const nextKey = useRef(2)
  const [title, setTitle] = useState('')
  const [options, setOptions] = useState<OptionDraft[]>([{ key: 1, value: '' }])
  const [closesAt, setClosesAt] = useState('')
  const [hideParticipants, setHideParticipants] = useState(false)
  const [formError, setFormError] = useState('')

  const setValue = (key: number, value: string) =>
    setOptions((all) => all.map((o) => (o.key === key ? { ...o, value } : o)))

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const parsed = optionInstants(options.map((o) => o.value))
    if ('error' in parsed) {
      setFormError(parsed.error)
      return
    }
    setFormError('')
    void run(async () => {
      const poll = await createPoll(
        title.trim(),
        parsed.instants,
        hideParticipants,
        deadlineInstant(closesAt)
      )
      if (poll) router.push(`/polls/${poll.id}`)
    }, 'Could not create the poll.')
  }

  return (
    <PageContainer size="form">
      <PageHeader
        title="New poll"
        breadcrumb={[{ label: 'Polls', href: '/polls' }, { label: 'New poll' }]}
      />
      <form onSubmit={submit} className="space-y-4">
        <Field label="Title" htmlFor="poll-title">
          <Input
            id="poll-title"
            value={title}
            maxLength={200}
            placeholder="Board game night"
            onChange={(e) => setTitle(e.target.value)}
          />
        </Field>
        <fieldset className="space-y-2">
          <legend className="text-sm font-medium">Dates and times</legend>
          {options.map((option, i) => (
            <div key={option.key} className="flex items-center gap-2">
              <Input
                type="datetime-local"
                aria-label={`Option ${i + 1}`}
                value={option.value}
                onChange={(e) => setValue(option.key, e.target.value)}
              />
              {options.length > 1 && (
                <RemoveButton
                  aria-label={`Remove option ${i + 1}`}
                  onClick={() => setOptions((all) => all.filter((o) => o.key !== option.key))}
                />
              )}
            </div>
          ))}
          <Button
            type="button"
            variant="secondary"
            disabled={options.length >= MAX_OPTIONS}
            onClick={() => setOptions((all) => [...all, { key: nextKey.current++, value: '' }])}
          >
            Add option
          </Button>
        </fieldset>
        <Field label="Deadline (optional)" htmlFor="poll-deadline">
          <Input
            id="poll-deadline"
            type="datetime-local"
            value={closesAt}
            onChange={(e) => setClosesAt(e.target.value)}
          />
        </Field>
        <Checkbox
          id="poll-hide-participants"
          label="Hide voters' names from other voters (you still see everyone)"
          checked={hideParticipants}
          onChange={(e) => setHideParticipants(e.target.checked)}
        />
        {(formError || error) && <Alert tone="danger">{formError || error}</Alert>}
        <Button type="submit" disabled={pending || !title.trim()}>
          {pending ? 'Creating…' : 'Create poll'}
        </Button>
      </form>
    </PageContainer>
  )
}
