import { redirect, type ActionFunctionArgs, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { accepted } from '@platform/lib/api.server'
import { Button } from '@/components/ui/button'
import { Link } from '@/components/ui/link'
import { PageHeader } from '@/components/ui/page-header'
import { family } from '../app'
import { familyApi, myFamily } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const { members } = await myFamily(visit)
  return members.length === 1 ? redirect('/') : null
}

export async function action(visit: ActionFunctionArgs) {
  accepted(visit, await familyApi(visit).DELETE('/family/me'))
  return redirect('/')
}

export default function LeavePage() {
  return (
    <AppFrame app={family}>
      <title>Leave family</title>
      <PageHeader title="Leave this family?" />
      <div className="space-y-6">
        <ul className="list-disc space-y-2 pl-5">
          <li>You no longer see what the family shares, also not what you added to it.</li>
          <li>It all stays with the others.</li>
          <li>They no longer see what you add from now on.</li>
          <li>Invites you sent are withdrawn.</li>
          <li>To come back you need a new invite.</li>
        </ul>
        <form method="post" className="flex flex-wrap gap-2">
          <Button type="submit" variant="destructive">
            Leave
          </Button>
          <Button asChild variant="secondary">
            <Link href="/">Stay</Link>
          </Button>
        </form>
      </div>
    </AppFrame>
  )
}
