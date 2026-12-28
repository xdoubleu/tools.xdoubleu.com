import { ArrowDown, ArrowUp, X } from 'lucide-react'
import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { KeepPlaceForm } from '@platform/components/KeepPlaceForm'
import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Button } from '@/components/ui/button'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { EmptyState } from '@/components/ui/states'
import { food } from '../app'
import { changeAisles } from '../lib/aisles'
import { foodApi, refuse, type Schemas } from '../lib/api.server'

type Asked = { id?: string }

const storeParams = ({ id = '' }: Asked) => ({ params: { path: { id } } })

const aislesOf = async (visit: Visit, params: Asked) =>
  answered(visit, await foodApi(visit).GET('/food/stores/{id}/categories', storeParams(params)))

export async function loader(visit: LoaderFunctionArgs) {
  const api = foodApi(visit)
  const [stores, categories, aisles] = await Promise.all([
    api.GET('/food/stores'),
    api.GET('/food/categories'),
    aislesOf(visit, visit.params)
  ])
  const placed = new Set(aisles.map(({ id }) => id))
  return {
    store: answered(visit, stores).find(({ id }) => id === visit.params.id) ?? refuse(404),
    aisles,
    others: answered(visit, categories).filter(({ id }) => !placed.has(id))
  }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const before = (await aislesOf(visit, visit.params)).map(({ id }) => id)
  const ids = changeAisles(before, text(form, 'id'), text(form, 'intent'))
  const answer = await foodApi(visit).PUT('/food/stores/{id}/categories', {
    ...storeParams(visit.params),
    body: { ids }
  })
  accepted(visit, answer)
  return redirect(new URL(visit.request.url).pathname)
}

type AisleProps = { category: Schemas['Named']; first: boolean; last: boolean }

function Aisle({ category: { id, name }, first, last }: AisleProps) {
  return (
    <GroupedListItem className="py-0 pr-1">
      <span className="min-w-0 flex-1 break-words font-medium">{name}</span>
      <KeepPlaceForm anchor="" fields={{ id }} className="flex">
        <Button
          type="submit"
          name="intent"
          value="up"
          variant="ghost"
          size="icon"
          aria-label={`Move ${name} up`}
          disabled={first}
        >
          <ArrowUp aria-hidden className="size-4" />
        </Button>
        <Button
          type="submit"
          name="intent"
          value="down"
          variant="ghost"
          size="icon"
          aria-label={`Move ${name} down`}
          disabled={last}
        >
          <ArrowDown aria-hidden className="size-4" />
        </Button>
        <Button
          type="submit"
          name="intent"
          value="remove"
          variant="ghost"
          size="icon"
          aria-label={`Take ${name} out of this store`}
        >
          <X aria-hidden className="size-4" />
        </Button>
      </KeepPlaceForm>
    </GroupedListItem>
  )
}

export default function StorePage() {
  const { store, aisles, others } = useLoaderData<typeof loader>()
  return (
    <AppFrame app={food}>
      <title>{store.name}</title>
      <PageHeader
        title={store.name}
        breadcrumb={[
          { label: 'Shopping list', href: '/shoppinglist' },
          { label: 'Settings', href: '/shoppinglist/settings' },
          { label: store.name }
        ]}
        description="The categories in the order you walk past them."
      />
      <div className="space-y-6">
        {aisles.length === 0 ? (
          <EmptyState placement="inline">No categories in this store yet.</EmptyState>
        ) : (
          <GroupedList aria-label="Order in the store">
            {aisles.map((category, i) => (
              <Aisle
                key={category.id}
                category={category}
                first={i === 0}
                last={i === aisles.length - 1}
              />
            ))}
          </GroupedList>
        )}
        {others.length > 0 && (
          <section className="space-y-2">
            <SectionHeading level="eyebrow" as="h2">
              Add at the end
            </SectionHeading>
            <div className="flex flex-wrap gap-2">
              {others.map(({ id, name }) => (
                <KeepPlaceForm key={id} anchor="" fields={{ id }}>
                  <Button type="submit" name="intent" value="add" variant="secondary">
                    {name}
                  </Button>
                </KeepPlaceForm>
              ))}
            </div>
          </section>
        )}
      </div>
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
