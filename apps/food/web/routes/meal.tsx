import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { LinkTabs } from '@platform/components/LinkTabs'
import { text } from '@platform/lib/forms'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { Select } from '@/components/ui/select'
import { food } from '../app'
import { MealFields } from '../components/MealFields'
import { MoreLines } from '../components/MoreLines'
import { foodApi, refuse } from '../lib/api.server'
import { dayLabel, readDay } from '../lib/days'
import {
  KINDS,
  kindOf,
  mealDraftOf,
  readKind,
  readMealDraft,
  type MealDraft
} from '../lib/mealForm'
import {
  loadMealForm,
  mealsOn,
  placeMeal,
  placeOf,
  removeMeal,
  saveMeal,
  slotNamed,
  visitorToday
} from '../lib/meals.server'
import { mealHref, planHref, SLOT_LABELS, SLOTS, type Meal } from '../lib/plan'

type Asked = { id?: string }

const idOf = ({ id = '' }: Asked) => id

const askedKind = ({ request }: LoaderFunctionArgs, meal: Meal) =>
  readKind(new URL(request.url).searchParams.get('kind')) ?? kindOf(meal)

async function mealOf(visit: LoaderFunctionArgs) {
  const id = idOf(visit.params)
  const meals = await mealsOn(visit, placeOf(visit))
  return meals.find((meal) => meal.id === id) ?? refuse(404)
}

export async function loader(visit: LoaderFunctionArgs) {
  const [meal, form] = await Promise.all([mealOf(visit), loadMealForm(visit)])
  return {
    ...form,
    meal,
    kind: askedKind(visit, meal),
    draft: mealDraftOf(meal, form.catalog.names),
    place: placeOf(visit),
    today: visitorToday(visit)
  }
}

type Attempt = { draft?: MealDraft; error?: string }

/** Moves or swaps the meal; the plan then opens at its new day. */
async function changeMoment(visit: ActionFunctionArgs, form: FormData, swap: boolean) {
  const place = placeOf(visit)
  const day = readDay(text(form, 'day')) ?? refuse()
  const path = { id: place.plan, meal: idOf(visit.params) }
  await placeMeal(visit, path, { day, slot: slotNamed(text(form, 'slot')) }, swap)
  return redirect(planHref({ ...place, day }))
}

export async function action(visit: ActionFunctionArgs) {
  const place = placeOf(visit)
  const meal = await mealOf(visit)
  const form = await visit.request.formData()
  const intent = text(form, 'intent')
  if (intent === 'move' || intent === 'swap') return changeMoment(visit, form, intent === 'swap')
  if (intent === 'delete') {
    await removeMeal(visit, place.plan, meal.id)
    return redirect(planHref(place))
  }

  const draft = readMealDraft(form)
  if (intent === 'more') return data<Attempt>({ draft })
  const params = { path: { id: place.plan, meal: meal.id } }
  const error = await saveMeal(visit, askedKind(visit, meal), draft, async (body) => [
    await foodApi(visit).PUT('/food/plans/{id}/meals/{meal}', { params, body })
  ])
  return error ? data<Attempt>({ draft, error }, 400) : redirect(planHref(place))
}

type MomentFormProps = { meal: Meal }

function MomentForm({ meal }: MomentFormProps) {
  return (
    <form method="post" className="space-y-3">
      <SectionHeading>Move</SectionHeading>
      <div className="flex gap-3">
        <Field label="Day" htmlFor="day" className="flex-1">
          <Input id="day" name="day" type="date" defaultValue={meal.day} required />
        </Field>
        <Field label="Moment" htmlFor="slot" className="flex-1">
          <Select id="slot" name="slot" defaultValue={meal.slot}>
            {SLOTS.map((slot) => (
              <option key={slot} value={slot}>
                {SLOT_LABELS[slot]}
              </option>
            ))}
          </Select>
        </Field>
      </div>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" name="intent" value="move" variant="secondary">
          Move there
        </Button>
        <Button type="submit" name="intent" value="swap" variant="secondary">
          Swap with what is there
        </Button>
      </div>
    </form>
  )
}

export default function MealPage() {
  const { recipes, catalog, meal, kind, draft, place, today } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const title = `${SLOT_LABELS[meal.slot]}, ${dayLabel(meal.day, today)}`
  const kindHref = (value: string) => `${mealHref(place, meal.id)}&kind=${value}`
  return (
    <AppFrame app={food}>
      <title>{title}</title>
      <PageHeader
        title={title}
        breadcrumb={[{ label: 'Meal plan', href: planHref(place) }, { label: title }]}
      />
      <div className="space-y-8">
        <form method="post" className="space-y-4">
          <LinkTabs
            aria-label="Kind of meal"
            tabs={KINDS.map(({ value, label }) => ({ href: kindHref(value), label }))}
            current={kindHref(kind)}
          />
          {attempt?.error && <Alert tone="danger">{attempt.error}</Alert>}
          <MealFields
            kind={kind}
            draft={attempt?.draft ?? draft}
            recipes={recipes}
            catalog={catalog}
          />
          <div className="flex flex-wrap gap-2">
            <Button type="submit">Save</Button>
            {kind === 'items' && <MoreLines />}
          </div>
        </form>
        <MomentForm meal={meal} />
        <ConfirmDelete what="meal" note="It goes from the plan. A recipe itself stays." />
      </div>
    </AppFrame>
  )
}
