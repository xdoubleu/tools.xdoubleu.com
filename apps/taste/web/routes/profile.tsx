import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { showDateTime } from '@platform/lib/times'
import { Alert } from '@/components/ui/alert'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { listHref } from '@/lib/listScope'
import { tasteOn } from '../app'
import { ListTabs } from '../components/ListTabs'
import { RefreshForm } from '../components/RefreshForm'
import { isShared, listQuery, refreshProblem, tasteApi, type Schemas } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const shared = isShared(visit)
  const params = { query: listQuery(shared) }
  const answer = await tasteApi(visit).GET('/taste/profile', { params })
  return { profile: answered(visit, answer), shared, timeZone: visitorTimeZone(visit.request) }
}

export async function action(visit: ActionFunctionArgs) {
  const shared = isShared(visit)
  const params = { query: listQuery(shared) }
  const answer = await tasteApi(visit).POST('/taste/profile/refresh', { params })
  const problem = refreshProblem(visit, answer)
  return problem ? data({ problem }, 400) : redirect(listHref('/profile', shared))
}

const LISTS = [
  { key: 'know', title: 'What you know' },
  { key: 'like', title: 'What you like' },
  { key: 'drifting', title: 'Drifting toward' },
  { key: 'bounce', title: 'Bounce off' }
] as const

type SectionsProps = { sections: Schemas['Sections'] }

function Sections({ sections }: SectionsProps) {
  return (
    <div className="space-y-6">
      <p className="break-words">{sections.summary}</p>
      <div className="grid grid-cols-1 gap-6 sm:grid-cols-2">
        {LISTS.filter(({ key }) => sections[key].length > 0).map(({ key, title }) => (
          <section key={key}>
            <SectionHeading>{title}</SectionHeading>
            <ul className="mt-1 list-disc space-y-1 pl-5 text-sm text-subtle">
              {sections[key].map((line, i) => (
                <li key={`${i}:${line}`} className="break-words">
                  {line}
                </li>
              ))}
            </ul>
          </section>
        ))}
      </div>
    </div>
  )
}

const NONE_YET =
  'No profile yet. One is written within the hour and weekly after that; refresh to ask for it now.'
const NO_MODEL = 'Profiles are written by a language model, which this server has no key for.'

type WrittenProps = { profile: Schemas['Profile']; timeZone: string }

function Written({ profile, timeZone }: WrittenProps) {
  const { sections, generatedAt, model, configured, pending } = profile
  if (!sections) {
    if (pending) return null
    return <EmptyState>{configured ? NONE_YET : NO_MODEL}</EmptyState>
  }
  return (
    <>
      <Sections sections={sections} />
      {generatedAt && (
        <p className="break-words text-sm text-muted">
          {`Written ${showDateTime(generatedAt, timeZone)} by ${model}`}
        </p>
      )}
    </>
  )
}

export default function ProfilePage() {
  const { profile, shared, timeZone } = useLoaderData<typeof loader>()
  const problem = useActionData<typeof action>()?.problem
  const { configured, pending, nextRefreshAt, lastError } = profile
  return (
    <AppFrame app={tasteOn(shared)} current={listHref('/profile', shared)}>
      <title>Taste profile</title>
      <PageHeader
        title={shared ? 'The family’s taste profile' : 'Your taste profile'}
        actions={
          configured && (
            <RefreshForm
              label="Refresh"
              pending={pending}
              waitUntil={nextRefreshAt}
              timeZone={timeZone}
            />
          )
        }
      />
      <ListTabs path="/profile" shared={shared} />
      <div className="space-y-4">
        {problem && <Alert tone="danger">{problem}</Alert>}
        {lastError && <Alert tone="warn">{lastError}</Alert>}
        {pending && <p className="text-sm text-muted">Writing your profile…</p>}
        <Written profile={profile} timeZone={timeZone} />
        <TimeZoneNote timeZone={timeZone} />
      </div>
    </AppFrame>
  )
}
