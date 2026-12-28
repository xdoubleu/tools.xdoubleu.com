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
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { GroupedList } from '@/components/ui/grouped-list'
import { PageHeader } from '@/components/ui/page-header'
import { EmptyState } from '@/components/ui/states'
import { food } from '../app'
import { CATEGORIES_FORM, ItemNameRow } from '../components/ItemNameRow'
import { getCatalog } from '../lib/catalog.server'
import { itemGroups, LEFT_OUT, MERGED } from '../lib/itemGroups'
import { changeItemNames } from '../lib/itemNames.server'

const PATH = '/shoppinglist/items'

export async function loader(visit: LoaderFunctionArgs) {
  const { names, categories } = await getCatalog(visit)
  const groups = itemGroups(names, categories)
  const asked = new URL(visit.request.url).searchParams.get('group')
  // The last item of a group may just have left it.
  const shown = groups.find(({ key }) => key === asked) ?? groups[0]
  return {
    groups: groups.map(({ key, title, items }) => ({ key, title, count: items.length })),
    shown,
    categories,
    // What isn't on the list by its own name can't take in another.
    targets: names.filter((one) => !one.excluded && !one.mergedInto).map(({ name }) => name)
  }
}

export async function action(visit: ActionFunctionArgs) {
  const error = await changeItemNames(visit)
  const { pathname, search } = new URL(visit.request.url)
  return error ? data({ error }, 400) : redirect(pathname + search)
}

export default function ItemsPage() {
  const { groups, shown, categories, targets } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const sorts = shown && shown.key !== MERGED && shown.key !== LEFT_OUT && categories.length > 0
  return (
    <AppFrame app={food}>
      <title>All items</title>
      <PageHeader
        title="All items"
        breadcrumb={[
          { label: 'Shopping list', href: '/shoppinglist' },
          { label: 'Settings', href: '/shoppinglist/settings' },
          { label: 'All items' }
        ]}
        description="Every name that your recipes, meals and shopping list use."
      />
      {shown ? (
        <div className="space-y-4">
          <ChoiceLinks
            aria-label="Groups"
            choices={groups.map(({ key, title, count }) => ({
              label: title,
              count,
              active: key === shown.key,
              href: `${PATH}?${new URLSearchParams({ group: key })}`
            }))}
          />
          {attempt && <Alert tone="danger">{attempt.error}</Alert>}
          <datalist id="targets">
            {targets.map((name) => (
              <option key={name} value={name} />
            ))}
          </datalist>
          <GroupedList aria-label={shown.title}>
            {shown.items.map((item) => (
              <ItemNameRow key={item.name} item={item} categories={categories} />
            ))}
          </GroupedList>
          {sorts && (
            <form method="post" id={CATEGORIES_FORM}>
              <Button type="submit" name="intent" value="categories">
                Save categories
              </Button>
            </form>
          )}
        </div>
      ) : (
        <EmptyState>Nothing here yet. Add a recipe or an item first.</EmptyState>
      )}
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
