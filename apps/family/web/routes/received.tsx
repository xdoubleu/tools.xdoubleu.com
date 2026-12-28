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
import { PageHeader } from '@/components/ui/page-header'
import { family } from '../app'
import { Picture } from '../components/Picture'
import { familyApi, myFamily } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const { members, received } = await myFamily(visit)
  const invite = received.find(({ id }) => id === visit.params.id)
  if (!invite) throw new Response(null, { status: 404 })
  return { fromId: invite.fromId, alone: members.length === 1 }
}

export async function action(visit: ActionFunctionArgs) {
  const params = { path: { id: visit.params.id ?? '' } }
  const api = familyApi(visit)
  const join = (await visit.request.formData()).get('intent') === 'join'
  accepted(
    visit,
    join
      ? await api.PUT('/received/{id}/accepted', { params })
      : await api.DELETE('/received/{id}', { params })
  )
  return redirect('/')
}

export default function ReceivedPage() {
  const { fromId, alone } = useLoaderData<typeof loader>()

  return (
    <AppFrame app={family}>
      <title>Join a family</title>
      <PageHeader title="Join this family?" />
      <div className="space-y-6">
        <Picture userId={fromId} alt="Who invites you" />
        <p>Only join if you know who this is.</p>
        <ul className="list-disc space-y-2 pl-5">
          <li>
            In the apps that work with a family, you see and can change what they share, also what
            they made before today.
          </li>
          <li>They see and can change what you add to it.</li>
          <li>It gives you no apps you don&apos;t have.</li>
          <li>
            You can leave at any time. What the family made together then stays with them, also what
            you added.
          </li>
        </ul>
        {!alone && (
          <Alert tone="warn">
            You leave the family you are in now, and no longer see what it shares.
          </Alert>
        )}
        <form method="post" className="flex flex-wrap gap-2">
          <Button type="submit" name="intent" value="join">
            Join
          </Button>
          <Button type="submit" name="intent" value="decline" variant="secondary">
            Decline
          </Button>
        </form>
      </div>
    </AppFrame>
  )
}
