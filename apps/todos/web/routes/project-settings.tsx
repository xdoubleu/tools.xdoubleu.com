import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { PageHeader } from '@/components/ui/page-header'
import { SettingsSection, SettingsSections } from '@/components/ui/settings-section'
import { todos } from '../app'
import { WebhooksManager } from '../components/WebhooksManager'
import { todosApi } from '../lib/api.server'
import { anchor, text } from '../lib/forms'
import { changeWebhook } from '../lib/webhooks.server'

export async function loader(visit: LoaderFunctionArgs) {
  const api = todosApi(visit)
  const projects = answered(visit, await api.GET('/projects'))
  const project = projects.find((one) => one.id === visit.params.id)
  if (!project) throw new Response(null, { status: 404 })
  const webhooks = answered(
    visit,
    await api.GET('/webhooks', { params: { query: { projectId: project.id } } })
  )
  return { projectId: project.id, name: project.name, webhooks }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  if (text(form, 'kind') !== 'webhook') throw new Response(null, { status: 400 })
  const error = await changeWebhook(visit, form)
  if (error) return data({ error }, 400)
  const url = new URL(visit.request.url)
  return redirect(`${url.pathname}${url.search}${anchor(form)}`)
}

export default function ProjectSettingsPage() {
  const { projectId, name, webhooks } = useLoaderData<typeof loader>()
  const refused = useActionData<typeof action>()
  return (
    <AppFrame app={todos} current="/lists">
      <title>{`${name} settings`}</title>
      <PageHeader
        title="Project settings"
        breadcrumb={[
          { label: 'Lists', href: '/lists' },
          { label: name, href: `/project/${projectId}` },
          { label: 'Settings' }
        ]}
      />
      <SettingsSections>
        <SettingsSection
          title="Webhooks"
          description="Let other services add tasks to this project through a personal address from Pocket ID."
        >
          <WebhooksManager projectId={projectId} webhooks={webhooks} error={refused?.error} />
        </SettingsSection>
      </SettingsSections>
    </AppFrame>
  )
}
