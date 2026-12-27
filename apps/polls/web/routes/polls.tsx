import { CalendarCheck } from 'lucide-react'
import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { showDate } from '@platform/lib/times'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Link } from '@/components/ui/link'
import { LinkCard } from '@/components/ui/link-card'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { pluralize } from '@/lib/format'
import { polls as app } from '../app'
import { pollsApi } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const polls = answered(visit, await pollsApi(visit).GET('/polls'))
  return { polls, timeZone: visitorTimeZone(visit.request) }
}

function NewPollLink() {
  return (
    <Button asChild>
      <Link href="/polls/new">New poll</Link>
    </Button>
  )
}

export default function PollsPage() {
  const { polls, timeZone } = useLoaderData<typeof loader>()

  return (
    <AppFrame app={app} current="/polls">
      <title>Polls</title>
      <PageHeader
        title="My polls"
        description="Share a link and let friends vote on the dates that suit them."
      />
      {polls.length === 0 ? (
        <EmptyState icon={CalendarCheck} action={<NewPollLink />}>
          No polls yet. Create one and share the link.
        </EmptyState>
      ) : (
        <ul className="space-y-3">
          {polls.map((poll) => (
            <li key={poll.id}>
              <LinkCard
                href={`/polls/${poll.id}`}
                linkClassName="flex items-center justify-between gap-4"
              >
                <span className="min-w-0">
                  <span className="block break-words font-semibold">{poll.title}</span>
                  <span className="text-sm text-muted">
                    {`${pluralize(poll.voteCount, 'vote')} · created ${showDate(poll.createdAt, timeZone)}`}
                  </span>
                </span>
                <Badge variant={poll.closed ? 'secondary' : 'success'}>
                  {poll.closed ? 'Closed' : 'Open'}
                </Badge>
              </LinkCard>
            </li>
          ))}
        </ul>
      )}
    </AppFrame>
  )
}
