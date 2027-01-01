import {
  data,
  redirect,
  useLoaderData,
  useParams,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { LinkTabs } from '@platform/components/LinkTabs'
import { PageHeaderSettingsLink } from '@/components/ui/page-header'
import { TaskList } from '../components/TaskList'
import { anchor, text } from '../lib/forms'
import { changeSection } from '../lib/sections.server'
import { changeTask, loadTagList } from '../lib/taskList.server'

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
    if (error) {
      return data({ error, kind: 'section' as const, intent: text(form, 'intent') }, 400)
    }
    const url = new URL(visit.request.url)
    return redirect(`${url.pathname}${url.search}${anchor(form)}`)
  }
  return changeTask(visit, form)
}

export default function ProjectPage() {
  const { name, list, sections, view } = useLoaderData<typeof loader>()
  const { id = '' } = useParams()
  const path = `/project/${id}`
  const boardPath = `${path}?view=board`
  return (
    <TaskList
      title={name}
      breadcrumb={[{ label: 'Lists', href: '/lists' }, { label: name }]}
      path={path}
      data={list}
      projectId={id}
      sections={sections}
      view={view}
      actions={
        <>
          <LinkTabs
            aria-label="View"
            current={view === 'board' ? boardPath : path}
            tabs={[
              { href: path, label: 'List' },
              { href: boardPath, label: 'Board' }
            ]}
          />
          <PageHeaderSettingsLink href={`${path}/settings`} />
        </>
      }
    />
  )
}
