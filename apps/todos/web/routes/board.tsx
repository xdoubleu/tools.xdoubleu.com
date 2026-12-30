import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { answered } from '@platform/lib/api.server'
import { SectionsManager } from '../components/SectionsManager'
import { TaskList } from '../components/TaskList'
import { todosApi } from '../lib/api.server'
import { anchor, text } from '../lib/forms'
import { changeSection } from '../lib/sections.server'
import { changeTask, loadTaskList } from '../lib/taskList.server'

export async function loader(visit: LoaderFunctionArgs) {
  const api = todosApi(visit)
  const projects = answered(visit, await api.GET('/projects'))
  const project = projects.find((item) => item.name === 'Factory') ?? projects[0]
  if (!project) throw new Response(null, { status: 404 })
  const [list, sections] = await Promise.all([
    loadTaskList(visit, { projectId: project.id }),
    api.GET('/sections', { params: { query: { projectId: project.id } } })
  ])
  return {
    projectId: project.id,
    name: project.name,
    list,
    sections: answered(visit, sections)
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  if (text(form, 'kind') === 'section') {
    const error = await changeSection(visit, form)
    if (error) return data({ error }, 400)
    const url = new URL(visit.request.url)
    return redirect(`${url.pathname}${url.search}${anchor(form)}`)
  }
  return changeTask(visit, form)
}

export default function BoardPage() {
  const { projectId, name, list, sections } = useLoaderData<typeof loader>()
  const refused = useActionData<typeof action>()
  return (
    <TaskList
      title={name}
      description="The admin Factory board."
      path="/board"
      data={list}
      sections={sections}
      view="board"
      before={<SectionsManager projectId={projectId} sections={sections} error={refused?.error} />}
    />
  )
}
