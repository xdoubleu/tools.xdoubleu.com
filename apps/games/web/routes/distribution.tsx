import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { LinkTabs } from '@platform/components/LinkTabs'
import { answered } from '@platform/lib/api.server'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { games } from '../app'
import { GameList } from '../components/GameList'
import { gamesApi } from '../lib/api.server'
import { changeList } from '../lib/games.server'
import { address, modeTabs, readMode, type Mode } from '../lib/library'

export async function loader(visit: LoaderFunctionArgs) {
  const { bucket = '' } = visit.params
  if (!/^\d{1,2}$/.test(bucket)) throw new Response(null, { status: 404 })
  const mode = readMode(new URL(visit.request.url).searchParams)
  const params = { path: { bucket: Number(bucket) }, query: { mode } }
  const range = await gamesApi(visit).GET('/games/distribution/{bucket}', { params })
  return { bucket, mode, range: answered(visit, range) }
}

export const action = changeList

export default function DistributionPage() {
  const { bucket, mode, range } = useLoaderData<typeof loader>()
  const hrefOf = (to: Mode) => address(`/distribution/${bucket}`, { mode: to })
  return (
    <AppFrame app={games}>
      <title>{`${range.label} complete`}</title>
      <PageHeader
        title={`${range.label} complete`}
        breadcrumb={[{ label: 'Stats', href: address('/stats', { mode }) }, { label: range.label }]}
      />
      <LinkTabs
        aria-label="Play mode"
        tabs={modeTabs(hrefOf)}
        current={hrefOf(mode)}
        className="mb-4"
      />
      {range.games.length === 0 ? (
        <EmptyState>No games in this range.</EmptyState>
      ) : (
        <GameList id="game" games={range.games} from={hrefOf(mode)} />
      )}
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
