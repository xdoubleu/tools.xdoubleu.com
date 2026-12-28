import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { CollectionGrid } from '@/components/ui/collection-grid'
import { ItemCard } from '@/components/ui/item-card'
import { PageHeader } from '@/components/ui/page-header'
import { ProgressBar } from '@/components/ui/progress-bar'
import { EmptyState } from '@/components/ui/states'
import { learningPaths } from '../app'
import { pathsApi, type Schemas } from '../lib/api.server'

const PER_PAGE = 20

export async function loader(visit: LoaderFunctionArgs) {
  const asked = Number(new URL(visit.request.url).searchParams.get('page'))
  const page = Number.isInteger(asked) && asked > 0 && asked < 100_000 ? asked : 1
  const query = { offset: (page - 1) * PER_PAGE, limit: PER_PAGE }
  const answer = await pathsApi(visit).GET('/learningpaths/paths', { params: { query } })
  return { page, ...answered(visit, answer) }
}

type PathCardProps = { path: Schemas['Summary'] }

function PathCard({ path }: PathCardProps) {
  const { id, title, goal, paused, moduleCount, itemCount, completedItemCount } = path
  return (
    <ItemCard
      href={`/${id}`}
      title={title}
      meta={[goal, `${moduleCount} module${moduleCount === 1 ? '' : 's'}`]
        .filter(Boolean)
        .join(' · ')}
      status={
        <div className="space-y-2">
          {paused && <Badge variant="secondary">Paused</Badge>}
          {itemCount > 0 && (
            <ProgressBar
              value={completedItemCount}
              max={itemCount}
              aria-label={`${title} progress`}
              valueText={`${completedItemCount} of ${itemCount} done`}
            />
          )}
        </div>
      }
    />
  )
}

type PagerProps = { page: number; hasMore: boolean }

function Pager({ page, hasMore }: PagerProps) {
  if (page === 1 && !hasMore) return null
  return (
    <nav aria-label="Pages" className="mt-6 flex justify-between gap-2">
      {page > 1 && (
        <Button asChild variant="secondary">
          <a href={page === 2 ? '/' : `/?page=${page - 1}`}>Previous</a>
        </Button>
      )}
      {hasMore && (
        <Button asChild variant="secondary" className="ml-auto">
          <a href={`/?page=${page + 1}`}>Next</a>
        </Button>
      )}
    </nav>
  )
}

export default function PathsPage() {
  const { page, paths, hasMore } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={learningPaths} current="/">
      <title>Learning paths</title>
      <PageHeader title="Learning paths" />
      {paths.length ? (
        <CollectionGrid>
          {paths.map((path) => (
            <PathCard key={path.id} path={path} />
          ))}
        </CollectionGrid>
      ) : (
        <EmptyState placement="page">No learning paths yet.</EmptyState>
      )}
      <Pager page={page} hasMore={hasMore} />
    </AppFrame>
  )
}
