import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { accepted, answered } from '@platform/lib/api.server'
import { anchor, text } from '@platform/lib/forms'
import { PageHeader } from '@/components/ui/page-header'
import { tasteOn } from '../app'
import { BacklogSection } from '../components/BacklogSection'
import { listQuery, tasteApi } from '../lib/api.server'

export async function loader(visit: LoaderFunctionArgs) {
  const api = tasteApi(visit)
  const [mine, family] = await Promise.all(
    [false, true].map((shared) =>
      api.GET('/taste/backlog', { params: { query: listQuery(shared) } })
    )
  )
  return { mine: answered(visit, mine), family: answered(visit, family) }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const params = {
    path: { app: text(form, 'app'), id: text(form, 'item') },
    query: listQuery(text(form, 'list') === 'family')
  }
  accepted(visit, await tasteApi(visit).PUT('/taste/backlog/{app}/{id}/kept', { params }))
  return redirect(`/backlog${anchor(form)}`)
}

export default function BacklogPage() {
  const { mine, family } = useLoaderData<typeof loader>()
  const of = (app: string) => mine.filter((verdict) => verdict.app === app)
  return (
    <AppFrame app={tasteOn(false)} current="/backlog">
      <title>Backlog triage</title>
      <PageHeader
        title="Backlog triage"
        description="What to read, watch and play next, and what to let go."
      />
      <div className="space-y-6">
        <BacklogSection id="books" title="Books" verdicts={of('books')} />
        <BacklogSection id="movies" title="Movies & series" verdicts={of('movies')} />
        <BacklogSection
          id="family"
          title="Family movies & series"
          description="The shared list, read as one person."
          verdicts={family}
          shared
        />
        <BacklogSection id="games" title="Games" verdicts={of('games')} />
      </div>
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
