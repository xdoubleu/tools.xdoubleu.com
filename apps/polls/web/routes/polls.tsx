import { CalendarCheck } from 'lucide-react'
import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { apiClient, showRefusal } from '@platform/lib/api.server'
import { showDate } from '@platform/lib/times'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Button } from '@/components/ui/button'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { ItemCard } from '@/components/ui/item-card'
import { Link } from '@/components/ui/link'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { pluralize } from '@/lib/format'
import { PollsService } from '@/lib/gen/polls/v1/polls_pb'

export async function loader(visit: LoaderFunctionArgs) {
  const { polls } = await apiClient(PollsService, visit).listPolls({}).catch(showRefusal(visit))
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
    <PageContainer>
      <title>Polls</title>
      <PageHeader
        title="Polls"
        breadcrumb={[{ label: 'All apps', href: '/' }, { label: 'Polls' }]}
        description="Share a link and let friends vote on the dates that suit them."
        actions={polls.length > 0 && <NewPollLink />}
      />
      {polls.length === 0 ? (
        <EmptyState icon={CalendarCheck} action={<NewPollLink />}>
          No polls yet. Create one and share the link.
        </EmptyState>
      ) : (
        <CollectionGrid>
          {polls.map((poll) => (
            <ItemCard
              key={poll.id}
              href={`/polls/${poll.id}`}
              title={poll.title}
              meta={`${pluralize(poll.voteCount, 'vote')} · created ${showDate(poll.createdAt, timeZone)}`}
            />
          ))}
        </CollectionGrid>
      )}
    </PageContainer>
  )
}
