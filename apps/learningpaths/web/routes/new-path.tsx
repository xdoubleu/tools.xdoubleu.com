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
import { newDraft } from '../lib/draft'
import { savePath } from '../lib/editor.server'

export async function loader(visit: LoaderFunctionArgs) {
  return { links: answered(visit, await pathsApi(visit).GET('/learningpaths/links')) }
}

export const action = (visit: ActionFunctionArgs) => savePath(visit)

export default function NewPathPage() {
  const { links } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>() ?? { draft: newDraft() }
  return (
    <AppFrame app={learningPaths} current="/new">
      <title>New learning path</title>
      <PageHeader
        title="New learning path"
        breadcrumb={[{ label: 'Paths', href: '/' }, { label: 'New' }]}
      />
      <PathForm links={links} {...attempt} />
    </AppFrame>
  )
}
