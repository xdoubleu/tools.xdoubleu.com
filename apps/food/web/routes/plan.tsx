import {
  redirect,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { LinkTabs } from '@platform/components/LinkTabs'
import { accepted } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { PageHeader } from '@/components/ui/page-header'
import { formatDateRange } from '@/lib/dates'
import { food } from '../app'
import { CalendarLink } from '../components/CalendarLink'
import { DayCard } from '../components/DayCard'
import { WeekGrid } from '../components/WeekGrid'
import { allPlans, allRecipes, foodApi, refuse } from '../lib/api.server'
import { changeCalendar, getCalendar } from '../lib/calendar.server'
import { addDays, readDay } from '../lib/days'
import { mealsBetween, placeMeal, slotNamed, visitorToday } from '../lib/meals.server'
import { DAYS_SHOWN } from '../lib/plan'

export async function loader(visit: LoaderFunctionArgs) {
  const { searchParams } = new URL(visit.request.url)
  const plans = await allPlans(visit)
  const asked = searchParams.get('plan')
  const plan = (asked ? plans.find(({ id }) => id === asked) : plans[0]) ?? refuse(404)
  const today = visitorToday(visit)
  const from = readDay(searchParams.get('from')) ?? today
  const days = Array.from({ length: DAYS_SHOWN }, (_, i) => addDays(from, i))
  const [meals, recipes, calendar] = await Promise.all([
    mealsBetween(visit, plan.id, [from, addDays(from, DAYS_SHOWN - 1)]),
    allRecipes(visit),
    getCalendar(visit, plan.id)
  ])
  const drafts = recipes.filter(({ draft }) => draft).map(({ id }) => id)
  const calendarOpen = searchParams.has('calendar')
  return { plans, plan, today, days, meals, drafts, calendar, calendarOpen }
}

export async function action(visit: ActionFunctionArgs) {
  const form = await visit.request.formData()
  const id = text(form, 'plan')
  const intent = text(form, 'intent')
  if (intent === 'move') {
    const meal = text(form, 'meal') || refuse()
    const day = readDay(text(form, 'day')) ?? refuse()
    const slot = slotNamed(text(form, 'slot'))
    await placeMeal(visit, { id, meal }, { day, slot }, false)
    const asked = new URL(visit.request.url).searchParams.get('from')
    const from = readDay(text(form, 'from')) ?? readDay(asked) ?? day
    return redirect(`/?${new URLSearchParams({ plan: id, from })}`)
  }
  if (intent) {
    await changeCalendar(visit, id, intent, form)
    return redirect(`/?${new URLSearchParams({ plan: id, calendar: '' })}`)
  }
  const params = { path: { id } }
  const body = { name: text(form, 'name') }
  accepted(visit, await foodApi(visit).PUT('/plans/{id}/name', { params, body }))
  return redirect(`/?${new URLSearchParams({ plan: id })}`)
}

export default function PlanPage() {
  const { plans, plan, today, days, meals, drafts, calendar, calendarOpen } =
    useLoaderData<typeof loader>()
  const [from] = days
  const weekHref = (day: string) => `/?${new URLSearchParams({ plan: plan.id, from: day })}`
  const planHref = (id: string) => `/?${new URLSearchParams({ plan: id })}`
  return (
    <AppFrame app={food} current="/">
      <title>Meal plan</title>
      <PageHeader
        title={plan.name}
        description={formatDateRange(from, days[DAYS_SHOWN - 1], new Date(`${today}T12:00`))}
      />
      {plans.length > 1 && (
        <LinkTabs
          aria-label="Meal plans"
          tabs={plans.map(({ id, name }) => ({ href: planHref(id), label: name }))}
          current={planHref(plan.id)}
          className="mb-4 max-w-full overflow-x-auto"
        />
      )}
      <nav aria-label="Weeks" className="mb-4 flex flex-wrap gap-2">
        <Button asChild variant="secondary">
          <a href={weekHref(addDays(from, -DAYS_SHOWN))}>Earlier</a>
        </Button>
        {from !== today && (
          <Button asChild variant="secondary">
            <a href={weekHref(today)}>Today</a>
          </Button>
        )}
        <Button asChild variant="secondary">
          <a href={weekHref(addDays(from, DAYS_SHOWN))}>Later</a>
        </Button>
      </nav>
      <div className="grid grid-cols-1 gap-4 sm:hidden" data-week-cards>
        {days.map((day) => (
          <DayCard
            key={day}
            place={{ plan: plan.id, from, day }}
            today={today}
            meals={meals.filter((meal) => meal.day === day)}
            drafts={drafts}
          />
        ))}
      </div>
      <WeekGrid
        plan={plan.id}
        from={from}
        today={today}
        days={days}
        meals={meals}
        drafts={drafts}
      />
      <details className="mt-6">
        <summary className="inline-flex min-h-11 cursor-pointer items-center text-sm text-muted">
          Rename this plan
        </summary>
        <form method="post" className="flex max-w-md gap-2">
          <Input type="hidden" name="plan" value={plan.id} readOnly />
          <Input
            name="name"
            aria-label="Name of the plan"
            defaultValue={plan.name}
            maxLength={200}
            required
          />
          <Button type="submit" variant="secondary">
            Rename
          </Button>
        </form>
      </details>
      <CalendarLink key={plan.id} plan={plan.id} calendar={calendar} open={calendarOpen} />
    </AppFrame>
  )
}
