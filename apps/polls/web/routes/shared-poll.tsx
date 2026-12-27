import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { Code, ConnectError } from '@connectrpc/connect'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { apiClient, showRefusal, type Visit } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { PublicPollsService, type PublicPoll } from '@/lib/gen/polls/v1/polls_pb'
import ResultsGrid, { TallyTable } from '../components/ResultsGrid'
import { VoteFormFields } from '../components/VoteFormFields'
import { completeAnswers, readFields, voteFields } from '../lib/voteForm'
import { readVote, voteCookie } from '../lib/voteCookie.server'

async function loadPoll(visit: Visit, token: string): Promise<PublicPoll> {
  const { poll } = await apiClient(PublicPollsService, visit)
    .getSharedPoll({ token })
    .catch(showRefusal(visit))
  if (!poll) throw new Error('the API sent no poll')
  return poll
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
const MESSAGES: Partial<Record<Code, string>> = {
  [Code.InvalidArgument]: 'Could not save your vote. Check your name and answers.',
  [Code.FailedPrecondition]: 'This poll closed in the meantime, so your vote was not saved.',
  [Code.ResourceExhausted]: 'This poll takes no more votes right now. Try again in a minute.'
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

  const client = apiClient(PublicPollsService, visit)
  const stored = await readVote(request)
  const back = `/polls/vote/${encodeURIComponent(token)}?saved`
  try {
    if (stored) {
      const { voteId, secret: voteSecret } = stored
      await client.updateVote({ token, voteId, voteSecret, name: fields.name, answers })
      return redirect(back)
    }
    const { vote, voteSecret } = await client.castVote({ token, name: fields.name, answers })
    if (!vote) throw new Error('the API sent no vote')
    const cookie = await voteCookie(token, { voteId: vote.id, secret: voteSecret })
    return redirect(back, { headers: { 'Set-Cookie': cookie } })
  } catch (err) {
    const error = MESSAGES[ConnectError.from(err).code]
    if (!error) throw err
    return data({ fields, error }, 400)
  }
}

export default function SharedPollPage() {
  const { poll, voted, fields, saved, timeZone } = useLoaderData<typeof loader>()
  const failed = useActionData<typeof action>()

  return (
    <PageContainer size="form">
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
        {poll.hideParticipants ? (
          <TallyTable
            options={poll.options}
            tallies={poll.tallies}
            winners={poll.winnerOptionIds}
            timeZone={timeZone}
          />
        ) : (
          poll.votes.length > 0 && (
            <ResultsGrid
              options={poll.options}
              votes={poll.votes}
              winners={poll.winnerOptionIds}
              timeZone={timeZone}
            />
          )
        )}
        <TimeZoneNote timeZone={timeZone} />
      </div>
    </PageContainer>
  )
}
