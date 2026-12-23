import { useState, type FormEvent } from 'react'
import { useAsyncAction } from '@/hooks/useAsyncAction'
import { useVoteActions } from '@/hooks/usePolls'
import type { Answer, PublicPoll } from '@/lib/gen/polls/v1/polls_pb'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { SectionHeading } from '@/components/ui/section-heading'
import { SegmentedTabs } from '@/components/ui/segmented-tabs'
import { formatDateTime } from '@/lib/dates'
import { ANSWERS, saveStoredVote, type StoredVote } from '@/lib/polls/votes'

const MAX_NAME = 50
const options = ANSWERS.map((a) => ({ value: String(a.value), label: a.label }))

type VoteFormProps = {
  token: string
  poll: PublicPoll
  /** This browser's saved vote, if it has voted before. */
  stored: StoredVote | null
}

/** Adds a vote, or edits this browser's own when it has voted before. */
export default function VoteForm({ token, poll, stored }: VoteFormProps) {
  const actions = useVoteActions(token)
  const { run, pending, error } = useAsyncAction()
  const own = stored ? poll.votes.find((v) => v.id === stored.voteId) : undefined
  const [name, setName] = useState(own?.name ?? '')
  const [answers, setAnswers] = useState<Record<string, Answer | undefined>>(() =>
    Object.fromEntries((own?.answers ?? []).map((a) => [a.optionId, a.answer]))
  )
  const [saved, setSaved] = useState(false)

  const complete = poll.options.every((o) => answers[o.id] !== undefined)

  const submit = (e: FormEvent) => {
    e.preventDefault()
    const list = poll.options.flatMap((o) => {
      const answer = answers[o.id]
      return answer === undefined ? [] : [{ optionId: o.id, answer }]
    })
    setSaved(false)
    void run(async () => {
      if (stored && own) {
        await actions.update(own.id, stored.secret, name.trim(), list)
      } else {
        const res = await actions.cast(name.trim(), list)
        if (res.vote) await saveStoredVote(token, { voteId: res.vote.id, secret: res.voteSecret })
      }
      setSaved(true)
    }, 'Could not save your vote. Try again.')
  }

  return (
    <Card>
      <form onSubmit={submit} className="space-y-4">
        <SectionHeading>{own ? 'Your vote' : 'Vote'}</SectionHeading>
        <Field label="Your name" htmlFor="voter-name">
          <Input
            id="voter-name"
            value={name}
            maxLength={MAX_NAME}
            autoComplete="given-name"
            onChange={(e) => setName(e.target.value)}
          />
        </Field>
        {poll.options.map((o) => (
          <div key={o.id} className="space-y-1">
            <p className="text-sm font-medium">{formatDateTime(o.startsAt)}</p>
            <SegmentedTabs
              aria-label={`Answer for ${formatDateTime(o.startsAt)}`}
              options={options}
              value={answers[o.id] === undefined ? null : String(answers[o.id])}
              onChange={(v) => setAnswers((all) => ({ ...all, [o.id]: Number(v) as Answer }))}
            />
          </div>
        ))}
        {error && <Alert tone="danger">{error}</Alert>}
        {saved && (
          <Alert tone="success">Your vote is saved. Come back to this link to change it.</Alert>
        )}
        <Button type="submit" disabled={pending || !name.trim() || !complete}>
          {pending ? 'Saving…' : own ? 'Update vote' : 'Submit vote'}
        </Button>
      </form>
    </Card>
  )
}
