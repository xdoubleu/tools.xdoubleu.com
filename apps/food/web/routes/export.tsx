import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { food } from '../app'
import { GroupLinks } from '../components/GroupLinks'
import { PreparedList } from '../components/PreparedList'
import { leftOut, loadExport, plannedGroups } from '../lib/shopping.server'

const PATH = '/shoppinglist/export'

export async function loader(visit: LoaderFunctionArgs) {
  const [list, groups] = await Promise.all([loadExport(visit), plannedGroups(visit)])
  return { ...list, groups, without: leftOut(visit) }
}

type Loaded = ReturnType<typeof useLoaderData<typeof loader>>

function Actions({ text, note, without }: Pick<Loaded, 'text' | 'note' | 'without'>) {
  const params = new URLSearchParams(without.map((one) => ['without', one]))
  return (
    <div className="flex flex-wrap gap-2">
      <Button asChild>
        <a href={`${PATH}.txt${params.size ? `?${params}` : ''}`}>Download</a>
      </Button>
      <Button type="button" variant="secondary" data-copy={text} hidden>
        Copy
      </Button>
      <Button type="button" variant="secondary" data-share={note} hidden>
        Share
      </Button>
      <p id="export-said" role="status" className="self-center text-sm text-muted" />
    </div>
  )
}

export default function ExportPage() {
  const { items, groups, without, text, note } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={food}>
      <title>Export shopping list</title>
      <PageHeader
        title="Export"
        breadcrumb={[{ label: 'Shopping list', href: '/shoppinglist' }, { label: 'Export' }]}
        description="What you added and what the meal plan needs, added up."
      />
      <div className="space-y-6">
        <GroupLinks path={PATH} groups={groups} without={without} />
        {items.length === 0 ? (
          <EmptyState>There is nothing to buy.</EmptyState>
        ) : (
          <>
            <Actions text={text} note={note} without={without} />
            <PreparedList aria-label="Everything" items={items} />
          </>
        )}
      </div>
      <script src="/food-export.js" />
    </AppFrame>
  )
}
