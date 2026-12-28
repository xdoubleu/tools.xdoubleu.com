import { ShoppingBasket } from 'lucide-react'
import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { answered } from '@platform/lib/api.server'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { GroupedList } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { PageHeader, PageHeaderLink, PageHeaderSettingsLink } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { food } from '../app'
import { GroupLinks } from '../components/GroupLinks'
import { ItemFields } from '../components/ItemFields'
import { PreparedList } from '../components/PreparedList'
import { ShoppingRow } from '../components/ShoppingRow'
import { foodApi, type Schemas } from '../lib/api.server'
import { getNames } from '../lib/names.server'
import type { Line } from '../lib/lines'
import { changeShopping } from '../lib/shoppingList.server'
import { leftOut, plannedGroups, plannedItems } from '../lib/shopping.server'
import { prepareForExport } from '../lib/shoppinglist/shoppingExport'
import { readTicks, tickKey } from '../lib/ticks'

export async function loader(visit: LoaderFunctionArgs) {
  const [shopping, names, planned, groups] = await Promise.all([
    foodApi(visit).GET('/food/shopping'),
    getNames(visit),
    plannedItems(visit),
    plannedGroups(visit)
  ])
  return {
    items: answered(visit, shopping),
    names,
    planned: prepareForExport([], planned),
    groups,
    without: leftOut(visit),
    ticks: readTicks(visit.request),
    adding: new URL(visit.request.url).searchParams.has('add')
  }
}

export async function action(visit: ActionFunctionArgs) {
  const outcome = await changeShopping(visit)
  if ('error' in outcome) return data(outcome, 400)
  return redirect(outcome.to, { headers: outcome.headers })
}

interface AddFormProps {
  names: Schemas['ItemName'][]
  /** What was refused, to correct. */
  line?: Line
  adding: boolean
}

function AddForm({ names, line, adding }: AddFormProps) {
  return (
    <form method="post" className="space-y-2">
      <div className="flex gap-2">
        <Input
          name="item"
          aria-label="New item"
          placeholder="What do you need?"
          list="item-names"
          autoComplete="off"
          enterKeyHint="done"
          defaultValue={line?.name}
          maxLength={200}
          required
          autoFocus={adding}
        />
        <Button type="submit" name="intent" value="add">
          Add
        </Button>
      </div>
      <datalist id="item-names">
        {names.map(({ name }) => (
          <option key={name} value={name} />
        ))}
      </datalist>
      <details open={line !== undefined}>
        <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm text-muted">
          Amount and unit
        </summary>
        <ItemFields id="new" line={line} />
      </details>
    </form>
  )
}

export default function ShoppingPage() {
  const { items, names, planned, groups, without, ticks, adding } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const exportQuery = new URLSearchParams(without.map((one) => ['without', one]))
  return (
    <AppFrame app={food} current="/shoppinglist">
      <title>Shopping list</title>
      <PageHeader
        title="Shopping list"
        actions={
          <>
            <PageHeaderLink
              href={`/shoppinglist/export${exportQuery.size ? `?${exportQuery}` : ''}`}
            >
              Export
            </PageHeaderLink>
            <PageHeaderSettingsLink href="/shoppinglist/settings" />
          </>
        }
      />
      <div className="space-y-6">
        {attempt && <Alert tone="danger">{attempt.error}</Alert>}
        <AddForm names={names} line={attempt?.line} adding={adding} />
        {items.length === 0 ? (
          <EmptyState icon={ShoppingBasket}>Nothing added yet.</EmptyState>
        ) : (
          <GroupedList aria-label="Added">
            {items.map((item) => (
              <ShoppingRow key={item.id} item={item} ticked={ticks.includes(tickKey(item.id))} />
            ))}
          </GroupedList>
        )}
        {(planned.length > 0 || without.length > 0) && (
          <section id="planned" className="space-y-3">
            <SectionHeading>From the meal plan</SectionHeading>
            <p className="text-sm text-muted">
              For the coming two weeks. Meals of today count until they are over, by the clock in
              Brussels.
            </p>
            <GroupLinks path="/shoppinglist" groups={groups} without={without} />
            {planned.length > 0 && <PreparedList aria-label="From the meal plan" items={planned} />}
          </section>
        )}
      </div>
      <script src="/food-list.js" />
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
