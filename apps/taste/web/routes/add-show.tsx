import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { answered, type Visit } from '@platform/lib/api.server'
import { anchor, text } from '@platform/lib/forms'
import { Alert } from '@/components/ui/alert'
import { Artwork } from '@/components/ui/artwork'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { tasteOn } from '../app'
import { saveProblem, tasteApi, type Schemas } from '../lib/api.server'

type Results = { found?: Schemas['Found'][]; problem?: string }

async function find(visit: Visit, query: string): Promise<Results> {
  if (query.length < 2) {
    // Asks for something small, to send someone without access away.
    answered(visit, await tasteApi(visit).GET('/taste/shows'))
    return query ? { problem: 'Search for at least two characters.' } : {}
  }
  const params = { query: { query: query.slice(0, 200) } }
  const answer = await tasteApi(visit).GET('/taste/search', { params })
  if (answer.response.status === 503) {
    return { problem: 'iTunes is unavailable right now. Try again later.' }
  }
  return { found: answered(visit, answer) }
}

export async function loader(visit: LoaderFunctionArgs) {
  const query = new URL(visit.request.url).searchParams.get('q')?.trim() ?? ''
  return { query, ...(await find(visit, query)) }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const body = { itunesId: Number(text(form, 'itunesId')) }
  const problem = saveProblem(visit, await tasteApi(visit).POST('/taste/shows', { body }))
  if (problem) return data({ problem }, 400)
  const { pathname, search } = new URL(visit.request.url)
  return redirect(pathname + search + anchor(form))
}

type FoundRowProps = { found: Schemas['Found'] }

function FoundRow({ found: { itunesId, title, author, artworkUrl, favourite } }: FoundRowProps) {
  const id = `show-${itunesId}`
  return (
    <GroupedListItem id={id} className="scroll-mt-4 flex-nowrap">
      <Artwork src={artworkUrl} title={title} size="square" />
      <div className="min-w-0 flex-1">
        <p className="break-words font-medium">{title}</p>
        {author && <p className="break-words text-xs text-muted">{author}</p>}
      </div>
      {favourite ? (
        <Badge variant="secondary">Favourite</Badge>
      ) : (
        <KeepPlaceForm anchor={id} fields={{ itunesId }}>
          <Button type="submit" aria-label={`Add ${title}`}>
            Add
          </Button>
        </KeepPlaceForm>
      )}
    </GroupedListItem>
  )
}

export default function AddShowPage() {
  const { query, found, problem } = useLoaderData<typeof loader>()
  const notAdded = useActionData<typeof action>()?.problem
  const wrong = notAdded ?? problem
  return (
    <AppFrame app={tasteOn(false)} current="/shows">
      <title>Add a show</title>
      <PageHeader title="Add a show" description="Search iTunes and favourite a show." />
      <form action="/shows/add" role="search" className="mb-6 flex gap-2">
        <Input
          type="search"
          name="q"
          aria-label="Search iTunes"
          placeholder="Show name…"
          autoComplete="off"
          defaultValue={query}
          autoFocus={!query}
          required
        />
        <Button type="submit">Search</Button>
      </form>
      {wrong && <Alert tone="danger">{wrong}</Alert>}
      {found?.length === 0 && <EmptyState>{`No podcasts match “${query}”.`}</EmptyState>}
      {found && found.length > 0 && (
        <GroupedList aria-label="Search results">
          {found.map((one) => (
            <FoundRow key={one.itunesId} found={one} />
          ))}
        </GroupedList>
      )}
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
