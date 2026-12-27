import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered, type Visit } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { polls } from '../app'
import { Results } from '../components/Results'
import { VoteFormFields } from '../components/VoteFormFields'
import { pollsApi, type Schemas } from '../lib/api.server'
import { completeAnswers, readFields, voteFields, type VoteFields } from '../lib/voteForm'
import { readVote, voteCookie } from '../lib/voteCookie.server'
import { votingPage } from '../lib/votes'

async function loadPoll(visit: Visit, token: string): Promise<Schemas['SharedPoll']> {
  const answer = await pollsApi(visit).GET('/polls/shared/{token}', { params: { path: { token } } })
  return answered(visit, answer)
}

export async function loader(visit: LoaderFunctionArgs) {
  const { request, params } = visit
  const poll = await loadPoll(visit, String(params.token))
  const stored = await readVote(request)
  return {
    poll,
    voted: stored !== null,
    fields: voteFields(poll.votes.find((v) => v.id === stored?.voteId)),
    saved: new URL(request.url).searchParams.has('saved'),
    timeZone: visitorTimeZone(request)
  }
}

// What the visitor can do something about; anything else is a real error.
const MESSAGES: Record<number, string | undefined> = {
  409: 'This poll closed in the meantime or is full, so your vote was not saved.',
  422: 'Could not save your vote. Check your name and answers.',
  429: 'This poll takes no more votes right now. Try again in a minute.'
}

export async function action(visit: ActionFunctionArgs) {
  const { request, params } = visit
  const token = String(params.token)
  const form = await request.formData()
  const poll = await loadPoll(visit, token)
  const fields = readFields(form, poll.options)
  const answers = completeAnswers(fields, poll.options)
  if (!answers) {
    return data({ fields, error: 'Fill in your name and an answer for every option.' }, 400)
  }

  const api = pollsApi(visit)
  const stored = await readVote(request)
  const back = `${votingPage(token)}?saved`
  const body = { name: fields.name, answers }
  if (stored) {
    const path = { token, id: stored.voteId }
    const changed = await api.PUT('/polls/shared/{token}/votes/{id}', {
      params: { path },
      body: { ...body, secret: stored.secret }
    })
    if (changed.response.ok) return redirect(back)
    return refused(fields, changed.response)
  }
  const cast = await api.POST('/polls/shared/{token}/votes', { params: { path: { token } }, body })
  if (!cast.data) return refused(fields, cast.response)
  const cookie = await voteCookie(token, { voteId: cast.data.id, secret: cast.data.secret })
  return redirect(back, { headers: { 'Set-Cookie': cookie } })
}

function refused(fields: VoteFields, { status }: Response) {
  const error = MESSAGES[status]
  if (!error) throw new Error(`the API answered ${status}`)
  return data({ fields, error }, 400)
}

export default function SharedPollPage() {
  const { poll, voted, fields, saved, timeZone } = useLoaderData<typeof loader>()
  const failed = useActionData<typeof action>()

  return (
    <AppFrame app={polls} guest>
      <title>{poll.title}</title>
      <PageHeader
        title={poll.title}
        description={poll.closed ? undefined : 'Pick what works for you for each option.'}
      />
      <div className="space-y-6">
        {failed && <Alert tone="danger">{failed.error}</Alert>}
        {saved && !failed && (
          <Alert tone="success">Your vote is saved. Come back to this link to change it.</Alert>
        )}
        {poll.closed ? (
          <Alert tone="info">This poll is closed, so no more votes can be added.</Alert>
        ) : (
          <VoteFormFields
            options={poll.options}
            fields={failed?.fields ?? fields}
            voted={voted}
            timeZone={timeZone}
          />
        )}
        {(poll.hideParticipants || poll.votes.length > 0) && (
          <section className="space-y-3">
            <SectionHeading>{poll.closed ? 'Result' : 'Answers so far'}</SectionHeading>
            <Results
              options={poll.options}
              votes={poll.votes}
              tallies={poll.hideParticipants ? poll.tallies : undefined}
              winners={poll.winners}
              timeZone={timeZone}
            />
          </section>
        )}
        <TimeZoneNote timeZone={timeZone} />
      </div>
    </AppFrame>
  )
}
