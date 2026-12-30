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
import { PageHeader, PageHeaderLink } from '@/components/ui/page-header'
import { SettingsSections } from '@/components/ui/settings-section'
import { todos } from '../app'
import { TagSection } from '../components/TagSection'
import { todosApi } from '../lib/api.server'
import { text } from '../lib/forms'
import { changeTag, type TagKind } from '../lib/tags.server'

/** Whether the visitor is in the Todos admin group that sees the Factory board. */
function isBoardAdmin(request: Request): boolean {
  const groups = request.headers.get('X-User-Groups') ?? ''
  return groups.split(',').includes('tools_admin')
}

export async function loader(visit: LoaderFunctionArgs) {
  const api = todosApi(visit)
  const [projects, labels] = await Promise.all([api.GET('/projects'), api.GET('/labels')])
  return {
    projects: answered(visit, projects),
    labels: answered(visit, labels),
    boardAdmin: isBoardAdmin(visit.request)
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const kind: TagKind = text(form, 'kind') === 'label' ? 'label' : 'project'
  const error = await changeTag(visit, kind, form)
  return error ? data({ kind, error }, 400) : redirect('/lists')
}

export default function ListsPage() {
  const { projects, labels, boardAdmin } = useLoaderData<typeof loader>()
  const refused = useActionData<typeof action>()
  const errorOf = (kind: TagKind) => (refused?.kind === kind ? refused.error : undefined)

  return (
    <AppFrame app={todos} current="/lists">
      <title>Projects and labels</title>
      <PageHeader
        title="Projects and labels"
        actions={
          <>
            {boardAdmin && <PageHeaderLink href="/board">Factory board</PageHeaderLink>}
            <PageHeaderLink href="/help">Shortcuts</PageHeaderLink>
          </>
        }
      />
      <SettingsSections>
        <TagSection
          kind="project"
          title="Projects"
          description="Group tasks. Tasks without one are in the Inbox."
          tags={projects}
          deleteNote="Its tasks move to the Inbox."
          error={errorOf('project')}
        />
        <TagSection
          kind="label"
          title="Labels"
          description="Tag tasks across projects."
          tags={labels}
          deleteNote="It is removed from its tasks."
          error={errorOf('label')}
        />
      </SettingsSections>
    </AppFrame>
  )
}
