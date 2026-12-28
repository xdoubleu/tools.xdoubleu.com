import {
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { PageHeader } from '@/components/ui/page-header'
import { learningPaths } from '../app'
import { PathForm } from '../components/PathForm'
import { pathsApi } from '../lib/api.server'
import { draftOf } from '../lib/draft'
import { savePath } from '../lib/editor.server'

export async function loader(visit: LoaderFunctionArgs) {
  const api = pathsApi(visit)
  const path = { id: String(visit.params.id) }
  const [found, links] = await Promise.all([
    api.GET('/learningpaths/paths/{id}', { params: { path } }),
    api.GET('/learningpaths/links')
  ])
  const saved = answered(visit, found)
  return {
    id: saved.id,
    title: saved.title,
    saved: draftOf(saved),
    links: answered(visit, links)
  }
}

export const action = (visit: ActionFunctionArgs) => savePath(visit, visit.params.id)

export default function EditPathPage() {
  const { id, title, saved, links } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>() ?? { draft: saved }
  return (
    <AppFrame app={learningPaths}>
      <title>{`Edit ${title}`}</title>
      <PageHeader
        title="Edit learning path"
        breadcrumb={[
          { label: 'Paths', href: '/' },
          { label: title, href: `/${id}` },
          { label: 'Edit' }
        ]}
      />
      <PathForm links={links} {...attempt} />
    </AppFrame>
  )
}
