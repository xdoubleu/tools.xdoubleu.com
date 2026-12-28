import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { accepted } from '@platform/lib/api.server'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Link } from '@/components/ui/link'
import { LinkCard } from '@/components/ui/link-card'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { family as app } from '../app'
import { Picture } from '../components/Picture'
import type { components } from '../lib/api'
import { familyApi, myFamily } from '../lib/api.server'

export const loader = (visit: LoaderFunctionArgs) => myFamily(visit)

/** Takes back an invite. */
export async function action(visit: ActionFunctionArgs) {
  const id = (await visit.request.formData()).get('withdraw')
  const path = { id: typeof id === 'string' ? id : '' }
  const { response } = await familyApi(visit).DELETE('/invites/{id}', { params: { path } })
  // Answered or taken back in the meantime: gone is what they wanted.
  if (response.status !== 404) accepted(visit, { response })
  return redirect('/')
}

type Overview = components['schemas']['Overview']
type ReceivedProps = Pick<Overview, 'received'>

function Received({ received }: ReceivedProps) {
  return received.map(({ id, fromId }) => (
    <LinkCard key={id} href={`/received/${id}`} linkClassName="flex items-center gap-4">
      <Picture userId={fromId} alt="Who invites you" />
      <span>
        <span className="block font-semibold">You are invited to a family</span>
        <span className="text-sm text-muted">See what that means, then join or decline.</span>
      </span>
    </LinkCard>
  ))
}

type SentProps = Pick<Overview, 'sent'>

function Sent({ sent }: SentProps) {
  return (
    <section>
      <SectionHeading>Waiting for an answer</SectionHeading>
      <ul className="space-y-2">
        {sent.map(({ id, email }) => (
          <li key={id}>
            <form method="post" className="flex items-center justify-between gap-4">
              <Input type="hidden" name="withdraw" value={id} readOnly />
              <span className="ph-no-capture min-w-0 break-words">{email}</span>
              <Button type="submit" variant="secondary" aria-label={`Withdraw invite to ${email}`}>
                Withdraw
              </Button>
            </form>
          </li>
        ))}
      </ul>
    </section>
  )
}

export default function FamilyPage() {
  const { members, sent, received, canBeInvited } = useLoaderData<typeof loader>()
  const alone = members.length === 1

  return (
    <AppFrame app={app} current="/">
      <title>Family</title>
      <PageHeader
        title="My family"
        description={
          alone
            ? 'It is just you. Invite someone to share with them.'
            : 'You share with each other in the apps that work with a family.'
        }
      />
      <div className="space-y-8">
        <Received received={received} />
        <ul className="flex flex-wrap gap-6">
          {members.map(({ id, you }) => (
            <li key={id} className="space-y-1 text-center text-sm">
              <Picture userId={id} alt={you ? '' : 'Family member'} />
              {you && <span>You</span>}
            </li>
          ))}
        </ul>
        {sent.length > 0 && <Sent sent={sent} />}
        {!canBeInvited && (
          <Alert tone="info">
            Invites can&apos;t reach you yet. Confirm your email address in{' '}
            <Link href="https://id.xdoubleu.com/settings/account" className="underline">
              Pocket ID
            </Link>{' '}
            first.
          </Alert>
        )}
        {!alone && (
          <Button asChild variant="secondary">
            <Link href="/leave">Leave this family…</Link>
          </Button>
        )}
      </div>
    </AppFrame>
  )
}
