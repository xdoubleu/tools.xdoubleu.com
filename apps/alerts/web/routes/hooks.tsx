import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { accepted, answered } from '@platform/lib/api.server'
import { showDateTime } from '@platform/lib/times'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardTitle } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection, SettingsSections } from '@/components/ui/settings-section'
import { EmptyState } from '@/components/ui/states'
import { alerts } from '../app'
import { alertsApi, type Schemas } from '../lib/api.server'
import { text } from '../lib/forms'
import { NEW_HOOK, readHook, type HookDraft } from '../lib/hooks'

const SAVE_ERROR = 'Could not save the hook. Check the name, URL and token.'

export async function loader(visit: LoaderFunctionArgs) {
  const hooks = answered(visit, await alertsApi(visit).GET('/alerts/todos-hooks'))
  return { hooks, timeZone: visitorTimeZone(visit.request) }
}

type Refused = {
  intent: 'add' | 'update'
  id?: string
  draft: HookDraft
  error: string
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const api = alertsApi(visit)
  const intent = text(form, 'intent')
  const id = text(form, 'id')
  const params = { path: { id } }

  if (intent === 'delete') {
    accepted(visit, await api.DELETE('/alerts/todos-hooks/{id}', { params }))
    return redirect('/hooks')
  }
  if (intent !== 'add' && intent !== 'update') {
    throw new Response(null, { status: 400 })
  }

  const { draft, body } = readHook(form)
  const answer =
    intent === 'add'
      ? await api.POST('/alerts/todos-hooks', { body })
      : await api.PUT('/alerts/todos-hooks/{id}', { params, body })
  if (answer.response.status === 422) {
    const error: Refused = { intent, id: id || undefined, draft, error: SAVE_ERROR }
    return data(error, 400)
  }
  const hook = answered(visit, answer)
  return redirect(`/hooks#hook-${hook.id}`)
}

type HookCardProps = {
  hook: Schemas['TodoHook']
  timeZone: string
  refused?: Refused
}

function HookCard({ hook, timeZone, refused }: HookCardProps) {
  const error = refused?.intent === 'update' && refused.id === hook.id ? refused.error : undefined
  const draft = refused?.intent === 'update' && refused.id === hook.id ? refused.draft : hook
  return (
    <Card id={`hook-${hook.id}`} className="space-y-3">
      <div>
        <CardTitle className="break-words">{hook.name}</CardTitle>
        <p className="text-sm text-muted">{`Created ${showDateTime(hook.createdAt, timeZone)}`}</p>
      </div>
      <Input readOnly value={hook.url} aria-label={`URL of ${hook.name}`} className="font-mono" />
      {error && <Alert tone="danger">{error}</Alert>}
      <details>
        <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm font-medium text-muted">
          Edit hook
        </summary>
        <div className="space-y-4 pb-2">
          <form method="post" className="space-y-4">
            <Input type="hidden" name="id" value={hook.id} readOnly />
            <Field label="Name" htmlFor={`hook-${hook.id}-name`}>
              <Input
                id={`hook-${hook.id}-name`}
                name="name"
                defaultValue={draft.name}
                maxLength={100}
                required
              />
            </Field>
            <Field label="URL" htmlFor={`hook-${hook.id}-url`}>
              <Input
                id={`hook-${hook.id}-url`}
                name="url"
                type="url"
                defaultValue={draft.url}
                maxLength={2048}
                required
              />
            </Field>
            <Field
              label="New token"
              htmlFor={`hook-${hook.id}-token`}
              hint="Leave empty to keep the stored token."
            >
              <Input
                id={`hook-${hook.id}-token`}
                name="token"
                type="password"
                autoComplete="new-password"
                maxLength={4096}
              />
            </Field>
            <Button type="submit" name="intent" value="update" variant="secondary">
              Save hook
            </Button>
          </form>
          <ConfirmDelete
            what="hook"
            note="Rules using it will fail until another hook is chosen."
            fields={{ id: hook.id }}
          />
        </div>
      </details>
    </Card>
  )
}

export default function HooksPage() {
  const { hooks, timeZone } = useLoaderData<typeof loader>()
  const refused = useActionData<typeof action>()
  const addRefused = refused?.intent === 'add' ? refused : undefined
  const draft = addRefused?.draft ?? NEW_HOOK
  return (
    <AppFrame app={alerts} current="/hooks">
      <title>Todos hooks</title>
      <PageHeader
        title="Todos hooks"
        description="Generic webhook endpoints in Todos that alerts can add tasks to."
      />
      <SettingsSections>
        <SettingsSection title="Hooks">
          {hooks.length === 0 ? (
            <EmptyState placement="inline">No Todos hooks yet. Add one below.</EmptyState>
          ) : (
            <div className="space-y-3">
              {hooks.map((hook) => (
                <HookCard key={hook.id} hook={hook} timeZone={timeZone} refused={refused} />
              ))}
            </div>
          )}
          <TimeZoneNote timeZone={timeZone} />
        </SettingsSection>
        <SettingsSection
          title="Add a hook"
          description="The token is sent with every task and is never shown again."
        >
          {addRefused && <Alert tone="danger">{addRefused.error}</Alert>}
          <form method="post" className="space-y-4">
            <Field label="Name" htmlFor="new-hook-name">
              <Input
                id="new-hook-name"
                name="name"
                defaultValue={draft.name}
                maxLength={100}
                required
              />
            </Field>
            <Field label="URL" htmlFor="new-hook-url">
              <Input
                id="new-hook-url"
                name="url"
                type="url"
                defaultValue={draft.url}
                maxLength={2048}
                required
              />
            </Field>
            <Field label="Token" htmlFor="new-hook-token">
              <Input
                id="new-hook-token"
                name="token"
                type="password"
                autoComplete="new-password"
                maxLength={4096}
                required
              />
            </Field>
            <Button type="submit" name="intent" value="add">
              Add hook
            </Button>
          </form>
        </SettingsSection>
      </SettingsSections>
    </AppFrame>
  )
}
