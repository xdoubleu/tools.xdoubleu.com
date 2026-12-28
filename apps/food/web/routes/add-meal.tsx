import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { LinkTabs } from '@platform/components/LinkTabs'
import { answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { PageHeader } from '@/components/ui/page-header'
import { food } from '../app'
import { MealFields } from '../components/MealFields'
import { MoreLines } from '../components/MoreLines'
import { Suggestions } from '../components/Suggestions'
import { foodApi } from '../lib/api.server'
import { dayLabel } from '../lib/days'
import { KINDS, NEW_MEAL, readKind, readMealDraft, type MealDraft } from '../lib/mealForm'
import {
  addMeal,
  fillDay,
  loadMealForm,
  placeOf,
  saveMeal,
  slotNamed,
  visitorToday
} from '../lib/meals.server'
import { addMealHref, planHref, SLOT_LABELS, WHOLE_DAY } from '../lib/plan'

/** What the address asks for; no slot means the whole day. */
function askedFor(url: string) {
  const { searchParams } = new URL(url)
  const named = searchParams.get('slot')
  return {
    slot: named === WHOLE_DAY ? undefined : slotNamed(named),
    kind: readKind(searchParams.get('kind')) ?? 'recipe'
  }
}

export async function loader(visit: LoaderFunctionArgs) {
  const place = placeOf(visit)
  const { slot, kind } = askedFor(visit.request.url)
  const params = { path: { id: place.plan }, query: { day: place.day, slot: slot ?? 'evening' } }
  const [form, suggestions] = await Promise.all([
    loadMealForm(visit),
    foodApi(visit).GET('/food/plans/{id}/suggestions', { params })
  ])
  return {
    ...form,
    suggestions: answered(visit, suggestions),
    place,
    slot,
    kind,
    today: visitorToday(visit)
  }
}

type Attempt = { draft: MealDraft; error?: string }

export async function action(visit: ActionFunctionArgs) {
  const place = placeOf(visit)
  const { slot, kind } = askedFor(visit.request.url)
  const form = await visit.request.formData()
  const draft = readMealDraft(form)
  const intent = text(form, 'intent')
  if (intent === 'more') return data<Attempt>({ draft })

  const error = await saveMeal(visit, kind, draft, async (content) =>
    slot ? [await addMeal(visit, place, slot, content)] : fillDay(visit, place, content)
  )
  if (error) return data<Attempt>({ draft, error }, 400)
  if (intent !== 'another') return redirect(planHref(place))
  return redirect(`${addMealHref(place, slot ?? WHOLE_DAY)}&kind=${kind}`)
}

export default function AddMealPage() {
  const { recipes, catalog, suggestions, place, slot, kind, today } = useLoaderData<typeof loader>()
  const attempt = useActionData<typeof action>()
  const day = dayLabel(place.day, today)
  const here = addMealHref(place, slot ?? WHOLE_DAY)
  const kindHref = (value: string) => `${here}&kind=${value}`
  const title = slot ? `${SLOT_LABELS[slot]}, ${day}` : `Fill ${day}`
  return (
    <AppFrame app={food}>
      <title>{title}</title>
      <PageHeader
        title={title}
        breadcrumb={[{ label: 'Meal plan', href: planHref(place) }, { label: title }]}
        description={slot ? undefined : 'This replaces everything planned on that day.'}
      />
      <div className="space-y-6">
        <LinkTabs
          aria-label="Kind of meal"
          tabs={KINDS.map(({ value, label }) => ({ href: kindHref(value), label }))}
          current={kindHref(kind)}
        />
        {attempt?.error && <Alert tone="danger">{attempt.error}</Alert>}
        <form method="post" className="space-y-4">
          <MealFields
            kind={kind}
            draft={attempt?.draft ?? NEW_MEAL}
            recipes={recipes}
            catalog={catalog}
          />
          <div className="flex flex-wrap gap-2">
            <Button type="submit">Save</Button>
            {slot && (
              <Button type="submit" name="intent" value="another" variant="secondary">
                Save and add another
              </Button>
            )}
            {kind === 'items' && <MoreLines />}
          </div>
        </form>
        {kind === 'recipe' && <Suggestions suggestions={suggestions} recipes={recipes} />}
      </div>
    </AppFrame>
  )
}
