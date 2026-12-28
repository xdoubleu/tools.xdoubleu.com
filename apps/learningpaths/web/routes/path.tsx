import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { accepted, answered } from '@platform/lib/api.server'
import { anchor, text } from '@platform/lib/forms'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { PageHeader } from '@/components/ui/page-header'
import { ProgressBar } from '@/components/ui/progress-bar'
import { SectionHeading } from '@/components/ui/section-heading'
import { learningPaths } from '../app'
import { LinkedResources } from '../components/LinkedResources'
import { ReminderNote } from '../components/ReminderNote'
import { Steps } from '../components/Steps'
import { pathsApi, type Schemas } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const api = pathsApi(visit)
  const path = { id: String(visit.params.id) }
  const [found, todoist, links] = await Promise.all([
    api.GET('/learningpaths/paths/{id}', { params: { path } }),
    api.GET('/learningpaths/todoist'),
    api.GET('/learningpaths/links')
  ])
  return {
    path: answered(visit, found),
    todoist: answered(visit, todoist),
    links: answered(visit, links)
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const id = visit.params.id ?? ''
  const api = pathsApi(visit)
  const params = { path: { id } }
  const intent = text(form, 'intent')

  switch (intent) {
    case 'delete':
      accepted(visit, await api.DELETE('/learningpaths/paths/{id}', { params }))
      return redirect('/')
    case 'pause':
    case 'resume': {
      const body = { paused: intent === 'pause' }
      accepted(visit, await api.PUT('/learningpaths/paths/{id}/paused', { params, body }))
      break
    }
    case 'done':
    case 'undone': {
      const item = { path: { id: text(form, 'id') } }
      const body = { completed: intent === 'done' }
      const change = { params: item, body }
      accepted(visit, await api.PUT('/learningpaths/items/{id}/completed', change))
      break
    }
    default:
      throw new Response(null, { status: 400 })
  }
  return redirect(`/${id}${anchor(form)}`)
}

const questionsIn = ({ quiz }: Schemas['Module']) =>
  `${quiz.length} question${quiz.length === 1 ? '' : 's'}`

type ModuleProps = { path: string; module: Schemas['Module'] }

function Module({ path, module }: ModuleProps) {
  return (
    <Card variant="inset">
      <SectionHeading className="mb-2">{module.title}</SectionHeading>
      <Steps items={module.items} />
      {module.quiz.length > 0 && (
        <div className="mt-3">
          {module.quizPassed ? (
            <Badge variant="success">Quiz passed</Badge>
          ) : (
            <Button asChild variant="secondary">
              <a href={`/${path}/quiz/${module.id}`}>{`Take quiz (${questionsIn(module)})`}</a>
            </Button>
          )}
        </div>
      )}
    </Card>
  )
}

type PathProps = { path: Schemas['Path'] }

function Actions({ path }: PathProps) {
  return (
    <>
      <KeepPlaceForm anchor="">
        <Button
          type="submit"
          name="intent"
          value={path.paused ? 'resume' : 'pause'}
          variant="secondary"
        >
          {path.paused ? 'Resume' : 'Pause'}
        </Button>
      </KeepPlaceForm>
      <Button asChild variant="secondary">
        <a href={`/${path.id}/edit`}>Edit</a>
      </Button>
    </>
  )
}

function Progress({ path }: PathProps) {
  const { itemCount, completedItemCount } = path
  if (!itemCount) return null
  return (
    <div className="space-y-1">
      <ProgressBar
        value={completedItemCount}
        max={itemCount}
        aria-label="Path progress"
        valueText={`${completedItemCount} of ${itemCount} items`}
      />
      <p className="text-sm text-muted">{`${completedItemCount}/${itemCount} items complete`}</p>
    </div>
  )
}

export default function PathPage() {
  const { path, todoist, links } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={learningPaths}>
      <title>{path.title}</title>
      <PageHeader
        title={path.title}
        breadcrumb={[{ label: 'Paths', href: '/' }, { label: path.title }]}
        description={path.goal || undefined}
        actions={<Actions path={path} />}
      />
      <div className="space-y-6">
        {path.routine && <p className="text-sm text-muted">{`Routine: ${path.routine}`}</p>}
        <ReminderNote paused={path.paused} todoist={todoist} />
        <Progress path={path} />
        {path.modules.map((module) => (
          <Module key={module.id} path={path.id} module={module} />
        ))}
        <LinkedResources resources={path.resources} links={links} />
        <ConfirmDelete what="path" note="Its modules and progress go too. This can’t be undone." />
      </div>
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
