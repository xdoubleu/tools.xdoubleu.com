import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { ChoiceLinks } from '@platform/components/ChoiceLinks'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { anchor, text } from '@platform/lib/forms'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { showDateTime } from '@platform/lib/times'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { listHref } from '@/lib/listScope'
import { tasteOn } from '../app'
import { DomainLinks } from '../components/DomainLinks'
import { ListTabs } from '../components/ListTabs'
import { PickCard } from '../components/PickCard'
import { RefreshForm } from '../components/RefreshForm'
import { isShared, listQuery, refreshProblem, saveProblem, tasteApi } from '../lib/api.server'
import { SAVED_VIEW } from '../lib/format'
import { changePick } from '../lib/changePick.server'
import { hrefWith, readDomain, readView, VIEWS } from '../lib/picks'

export async function loader(visit: LoaderFunctionArgs) {
  const { searchParams } = new URL(visit.request.url)
  const shared = isShared(visit)
  const view = readView(searchParams)
  const domain = readDomain(searchParams)
  const chosen = view === SAVED_VIEW ? { saved: true } : { track: view }
  const query = { ...listQuery(shared), domain, ...chosen }
  const answer = await tasteApi(visit).GET('/taste/picks', { params: { query } })
  return {
    ...answered(visit, answer),
    shared,
    view,
    domain,
    params: searchParams.toString(),
    timeZone: visitorTimeZone(visit.request)
  }
}

async function change(visit: ActionFunctionArgs, form: FormData) {
  const api = tasteApi(visit)
  switch (text(form, 'intent')) {
    case 'refresh': {
      const params = { query: listQuery(isShared(visit)) }
      return refreshProblem(visit, await api.POST('/taste/picks/refresh', { params }))
    }
    case 'email': {
      const body = { enabled: text(form, 'enabled') === 'true' }
      return saveProblem(visit, await api.PUT('/taste/picks/email', { body }))
    }
    default:
      return changePick(visit, form)
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const problem = await change(visit, form)
  if (problem) return data({ problem }, 400)
  const { pathname, search } = new URL(visit.request.url)
  return redirect(pathname + search + anchor(form))
}

type EmailFormProps = { on: boolean }

function EmailForm({ on }: EmailFormProps) {
  return (
    <section id="email" className="mt-6 scroll-mt-4">
      <KeepPlaceForm
        anchor="email"
        fields={{ intent: 'email', enabled: String(!on) }}
        className="flex flex-wrap items-center gap-3"
      >
        <p className="text-sm">
          {on ? 'You get a mail when new picks are ready.' : 'You get no mail about new picks.'}
        </p>
        <Button type="submit" variant="secondary">
          {on ? 'Stop the mails' : 'Email me about new picks'}
        </Button>
      </KeepPlaceForm>
    </section>
  )
}

const NOTHING_SAVED = 'Nothing saved yet. Saved picks stay here across runs.'
const NO_PICKS =
  'No picks yet. They are written after your profile, weekly or when you refresh either.'

export default function PicksPage() {
  const page = useLoaderData<typeof loader>()
  const { picks, shared, view, domain, params, timeZone, generatedAt } = page
  const problem = useActionData<typeof action>()?.problem
  const saved = view === SAVED_VIEW
  return (
    <AppFrame app={tasteOn(shared)} current={listHref('/', shared)}>
      <title>Taste</title>
      <PageHeader
        title="Recommendations"
        actions={
          page.configured && (
            <RefreshForm
              label="Refresh picks"
              pending={page.pending}
              waitUntil={page.nextRefreshAt}
              timeZone={timeZone}
            />
          )
        }
      />
      <ListTabs path="/" shared={shared} />
      <div className="mb-6 space-y-3">
        {problem && <Alert tone="danger">{problem}</Alert>}
        <ChoiceLinks
          aria-label="Track"
          choices={VIEWS.map(({ value, label }) => ({
            href: hrefWith('/', params, { view: value === VIEWS[0].value ? '' : value }),
            label,
            active: value === view
          }))}
        />
        <DomainLinks path="/" params={params} domain={domain} />
        {page.lastError && <Alert tone="warn">{page.lastError}</Alert>}
        {page.pending && <p className="text-sm text-muted">Writing new picks…</p>}
      </div>
      {picks.length === 0 && <EmptyState>{saved ? NOTHING_SAVED : NO_PICKS}</EmptyState>}
      <ul className="space-y-3" aria-label="Recommendations">
        {picks.map((pick) => (
          <li key={pick.id} id={`pick-${pick.id}`} className="scroll-mt-4">
            <PickCard pick={pick} withTrack={saved} />
          </li>
        ))}
      </ul>
      {!saved && generatedAt && (
        <p className="mt-4 text-sm text-muted">
          {`Picked ${showDateTime(generatedAt, timeZone)}, each checked against its catalog.`}
        </p>
      )}
      <TimeZoneNote timeZone={timeZone} />
      {!shared && <EmailForm on={page.email} />}
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
