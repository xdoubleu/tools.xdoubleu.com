import { CalendarCheck } from 'lucide-react'
import { usePolls } from '../hooks/usePolls'
import { Button } from '@/components/ui/button'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { ItemCard } from '@/components/ui/item-card'
import { Link } from '@/components/ui/link'
import { PageContainer } from '@/components/ui/page-container'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { formatDate } from '@/lib/dates'
import { pluralize } from '@/lib/format'

export default function PollsListClient() {
  const { data, error, isLoading } = usePolls()
  const polls = data?.polls ?? []

  return (
    <PageContainer>
      <PageHeader
        title="Polls"
        description="Share a link and let friends vote on the dates that suit them."
        actions={
          <Button asChild>
            <Link href="/polls/new">New poll</Link>
          </Button>
        }
      />
      {isLoading && <LoadingState placement="page" label="polls" />}
      {error && <ErrorState placement="page" what="polls" />}
      {data && polls.length === 0 && (
        <EmptyState
          placement="page"
          icon={CalendarCheck}
          action={
            <Button asChild>
              <Link href="/polls/new">New poll</Link>
            </Button>
          }
        >
          No polls yet. Create one and share the link.
        </EmptyState>
      )}
      {polls.length > 0 && (
        <CollectionGrid>
          {polls.map((poll) => (
            <ItemCard
              key={poll.id}
              href={`/polls/${poll.id}`}
              title={poll.title}
              meta={`${pluralize(poll.voteCount, 'vote')} · created ${formatDate(poll.createdAt)}`}
            />
          ))}
        </CollectionGrid>
      )}
    </PageContainer>
  )
}
