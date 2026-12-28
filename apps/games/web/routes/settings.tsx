import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { accepted, answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection } from '@/components/ui/settings-section'
import { games } from '../app'
import { gamesApi } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const settings = answered(visit, await gamesApi(visit).GET('/games/settings'))
  return { ...settings, saved: new URL(visit.request.url).searchParams.has('saved') }
}

export async function action(visit: ActionFunctionArgs) {
  const steamUserId = text(await visit.request.formData(), 'steamUserId')
  const saved = await gamesApi(visit).PUT('/games/settings', { body: { steamUserId } })
  if (saved.response.status === 422) {
    return data({ steamUserId, error: 'This is a number of at most 20 digits.' }, 400)
  }
  accepted(visit, saved)
  return redirect('/settings?saved')
}

export default function SettingsPage() {
  const { steamUserId, saved } = useLoaderData<typeof loader>()
  const refused = useActionData<typeof action>()
  return (
    <AppFrame app={games} current="/settings">
      <title>Games settings</title>
      <PageHeader title="Settings" />
      {saved && !refused && (
        <Alert tone="success" className="mb-4">
          {'Saved. Refresh your '}
          <a href="/" className="underline">
            library
          </a>
          {' to get its games.'}
        </Alert>
      )}
      <form method="post" className="space-y-6">
        <SettingsSection title="Steam">
          <Field
            label="Steam user ID"
            htmlFor="steamUserId"
            hint="Leave it empty to stop getting games from Steam."
            error={refused?.error}
          >
            <Input
              id="steamUserId"
              name="steamUserId"
              inputMode="numeric"
              autoComplete="off"
              defaultValue={refused?.steamUserId ?? steamUserId}
              aria-describedby={refused && 'steamUserId-error'}
            />
          </Field>
        </SettingsSection>
        <Button type="submit">Save</Button>
      </form>
    </AppFrame>
  )
}
