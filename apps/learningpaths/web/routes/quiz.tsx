import {
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { learningPaths } from '../app'
import { Quiz } from '../components/Quiz'
import { pathsApi } from '../lib/api.server'

async function quizOf(visit: ActionFunctionArgs) {
  const { id = '', moduleId } = visit.params
  const params = { path: { id } }
  const path = answered(visit, await pathsApi(visit).GET('/learningpaths/paths/{id}', { params }))
  const module = path.modules.find((m) => m.id === moduleId)
  if (!module) throw new Response(null, { status: 404 })
  return { path, module }
}

export async function loader(visit: LoaderFunctionArgs) {
  const { path, module } = await quizOf(visit)
  return { id: path.id, title: path.title, module }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const { path, module } = await quizOf(visit)
  const answers = module.quiz.map((_, i) => {
    const chosen = text(form, `q${i}`)
    return chosen ? Number(chosen) : -1
  })
  const params = { path: { id: path.id, moduleId: module.id } }
  const api = pathsApi(visit)
  const graded = await api.POST('/learningpaths/paths/{id}/modules/{moduleId}/quiz', {
    params,
    body: { answers }
  })
  return { answers, result: answered(visit, graded) }
}

export default function QuizPage() {
  const { id, title, module } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const name = `Quiz: ${module.title}`
  return (
    <AppFrame app={learningPaths}>
      <title>{name}</title>
      <PageHeader
        title={name}
        breadcrumb={[
          { label: 'Paths', href: '/' },
          { label: title, href: `/${id}` },
          { label: 'Quiz' }
        ]}
      />
      {module.quiz.length ? (
        <Quiz path={id} module={module} attempt={attempt} />
      ) : (
        <EmptyState placement="page">This module has no quiz.</EmptyState>
      )}
    </AppFrame>
  )
}
