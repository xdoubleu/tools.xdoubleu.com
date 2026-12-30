import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  useParams,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { LinkTabs } from '@platform/components/LinkTabs'
import { SectionsManager } from '../components/SectionsManager'
import { TaskList } from '../components/TaskList'
import { WebhooksManager } from '../components/WebhooksManager'
import { anchor, text } from '../lib/forms'
import { changeSection } from '../lib/sections.server'
import { changeTask, loadTagList } from '../lib/taskList.server'
import { changeWebhook } from '../lib/webhooks.server'

export async function loader(visit: LoaderFunctionArgs) {
  const tag = await loadTagList(visit, 'project', visit.params)
  const view: 'list' | 'board' =
    new URL(visit.request.url).searchParams.get('view') === 'board' ? 'board' : 'list'
  return { ...tag, view }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const kind = text(form, 'kind')
  if (kind === 'section') {
    const error = await changeSection(visit, form)
    if (error) return data({ error, kind: 'section' as const }, 400)
    const url = new URL(visit.request.url)
    return redirect(`${url.pathname}${url.search}${anchor(form)}`)
  }
  if (kind === 'webhook') {
    const result = await changeWebhook(visit, form)
    if (result.error) {
      return data({ error: result.error, kind: 'webhook' as const, webhookSecret: undefined }, 400)
    }
    if (result.secret) {
      return data({ error: undefined, kind: 'webhook' as const, webhookSecret: result.secret })
    }
    const url = new URL(visit.request.url)
    return redirect(`${url.pathname}${url.search}${anchor(form)}`)
  }
  return changeTask(visit, form)
}

export default function ProjectPage() {
  const { name, list, sections, webhooks, origin, view } = useLoaderData<typeof loader>()
  const refused = useActionData<typeof action>()
  const sectionError = refused?.kind === 'section' ? refused.error : undefined
  const webhookError = refused?.kind === 'webhook' ? refused.error : undefined
  const webhookSecret = refused?.kind === 'webhook' ? refused.webhookSecret : undefined
  const { id = '' } = useParams()
  const path = `/project/${id}`
  const boardPath = `${path}?view=board`
  return (
    <TaskList
      title={name}
      breadcrumb={[{ label: 'Lists', href: '/lists' }, { label: name }]}
      path={path}
      data={list}
      sections={sections}
      view={view}
      actions={
        <LinkTabs
          aria-label="View"
          current={view === 'board' ? boardPath : path}
          tabs={[
            { href: path, label: 'List' },
            { href: boardPath, label: 'Board' }
          ]}
        />
      }
      before={
        <>
          <SectionsManager projectId={id} sections={sections} error={sectionError} />
          <WebhooksManager
            projectId={id}
            origin={origin}
            webhooks={webhooks}
            error={webhookError}
            secret={webhookSecret}
          />
        </>
      }
    />
  )
}
