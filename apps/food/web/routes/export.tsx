import { useLoaderData, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { Select } from '@/components/ui/select'
import { EmptyState } from '@/components/ui/states'
import { pluralize } from '@/lib/format'
import { food } from '../app'
import { GroupLinks } from '../components/GroupLinks'
import { PreparedList } from '../components/PreparedList'
import { leftOut, loadExport, plannedGroups } from '../lib/shopping.server'

const PATH = '/shoppinglist/export'

export async function loader(visit: LoaderFunctionArgs) {
  const [list, groups] = await Promise.all([loadExport(visit), plannedGroups(visit)])
  return { ...list, groupsOfPlan: groups, without: leftOut(visit) }
}

type Loaded = ReturnType<typeof useLoaderData<typeof loader>>
type ListProps = { list: Loaded }

function StoreForm({ list: { stores, store, without } }: ListProps) {
  if (stores.length === 0) return null
  return (
    <form className="flex items-end gap-2">
      {without.map((group) => (
        <Input key={group} type="hidden" name="without" value={group} readOnly />
      ))}
      <Field label="In the order of a store" htmlFor="store" className="flex-1">
        <Select id="store" name="store" defaultValue={store}>
          <option value="">No store</option>
          {stores.map(({ id, name }) => (
            <option key={id} value={id}>
              {name}
            </option>
          ))}
        </Select>
      </Field>
      <Button type="submit" variant="secondary">
        Show
      </Button>
    </form>
  )
}

function Warnings({ list }: ListProps) {
  const { uncategorized, unordered } = list
  return (
    <>
      {'noAisles' in list && (
        <Alert tone="warn">This store has no categories yet, so the list has no order.</Alert>
      )}
      {uncategorized > 0 && (
        <Alert tone="warn">
          {`${pluralize(uncategorized, 'item')} without a category, so under Other.`}
        </Alert>
      )}
      {unordered > 0 && (
        <Alert tone="warn">
          {`${pluralize(unordered, 'item')} in a category that this store doesn’t have, so under Other.`}
        </Alert>
      )}
    </>
  )
}

function Actions({ list: { text, note, store, without } }: ListProps) {
  const params = new URLSearchParams(without.map((one) => ['without', one]))
  if (store) params.set('store', store)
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
  const list = useLoaderData<typeof loader>()
  const { items, groups, groupsOfPlan, without, store } = list
  return (
    <AppFrame app={food}>
      <title>Export shopping list</title>
      <PageHeader
        title="Export"
        breadcrumb={[{ label: 'Shopping list', href: '/shoppinglist' }, { label: 'Export' }]}
        description="What you added and what the meal plan needs, added up."
      />
      <div className="space-y-6">
        <StoreForm list={list} />
        <GroupLinks path={PATH} groups={groupsOfPlan} without={without} store={store} />
        <Warnings list={list} />
        {items.length === 0 ? (
          <EmptyState>There is nothing to buy.</EmptyState>
        ) : (
          <Actions list={list} />
        )}
        {items.length > 0 && !groups && <PreparedList aria-label="Everything" items={items} />}
        {groups?.map(({ category, items: some }) => (
          <section key={category} className="space-y-2">
            <SectionHeading level="eyebrow" as="h2">
              {category}
            </SectionHeading>
            <PreparedList aria-label={category} items={some} />
          </section>
        ))}
      </div>
      <script src="/food-export.js" />
    </AppFrame>
  )
}
