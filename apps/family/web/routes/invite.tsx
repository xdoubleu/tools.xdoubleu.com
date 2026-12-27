import {
  data,
  redirect,
  useActionData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { accepted } from '@platform/lib/api.server'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { family } from '../app'
import { familyApi, myFamily } from '../lib/api.server'

/** Asks for the family only to send someone without access away before they fill in the form. */
export async function loader(visit: LoaderFunctionArgs) {
  await myFamily(visit)
  return null
}

const REFUSED: Partial<Record<number, string>> = {
  409: 'Your family has too many open invites. Withdraw one first.',
  422: 'Fill in the email address of someone else.'
}

export async function action(visit: ActionFunctionArgs) {
  const typed = (await visit.request.formData()).get('email')
  const email = typeof typed === 'string' ? typed : ''
  const answer = await familyApi(visit).POST('/invites', { body: { email } })
  const error = REFUSED[answer.response.status]
  if (error) return data({ email, error }, 400)
  accepted(visit, answer)
  return redirect('/')
}

export default function InvitePage() {
  const failed = useActionData<typeof action>()

  return (
    <AppFrame app={family} current="/invite">
      <title>Invite</title>
      <PageHeader
        title="Invite someone"
        description="They join your family once they accept. You then see and can change what the family shares, and so can they."
      />
      <form method="post" className="space-y-4">
        <Field
          label="Email address"
          htmlFor="email"
          hint="The one they sign in with. No email is sent: tell them to open Family."
          error={failed?.error}
        >
          <Input
            id="email"
            name="email"
            type="email"
            autoComplete="off"
            className="ph-no-capture"
            defaultValue={failed?.email}
            aria-describedby={failed ? 'email-error' : undefined}
            required
          />
        </Field>
        <Button type="submit">Invite</Button>
      </form>
    </AppFrame>
  )
}
