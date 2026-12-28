import { Pencil, Plus } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { SectionHeading } from '@/components/ui/section-heading'
import { pluralize } from '@/lib/format'
import { dayLabel } from '../lib/days'
import {
  addMealHref,
  mealHref,
  mealName,
  SLOT_LABELS,
  SLOTS,
  WHOLE_DAY,
  type Meal,
  type Place
} from '../lib/plan'

interface DayCardProps {
  place: Place
  today: string
  meals: Meal[]
  /** The IDs of the recipes that are drafts. */
  drafts: string[]
}

interface MealRowProps extends Pick<DayCardProps, 'place' | 'drafts'> {
  meal: Meal
}

function MealRow({ place, meal, drafts }: MealRowProps) {
  const name = mealName(meal)
  return (
    <li className="flex items-center gap-1">
      <div className="min-w-0 flex-1 break-words">
        {meal.recipeId ? (
          <Button
            asChild
            variant="link"
            className="max-w-full flex-wrap justify-start gap-x-2 whitespace-normal text-left text-base sm:min-h-9"
          >
            <a href={`/recipes/${meal.recipeId}?servings=${meal.servings}`}>
              <span className="min-w-0 break-words">{name}</span>
              <span className="text-sm font-normal text-muted">
                {pluralize(meal.servings, 'serving')}
              </span>
            </a>
          </Button>
        ) : (
          <p>{name}</p>
        )}
        {drafts.includes(meal.recipeId) && <Badge variant="warn">Draft</Badge>}
        {meal.event && <Badge variant="secondary">Event</Badge>}
      </div>
      <Button asChild variant="ghost" size="icon">
        <a href={mealHref(place, meal.id)} aria-label={`Change ${name}`}>
          <Pencil aria-hidden className="size-4" />
        </a>
      </Button>
    </li>
  )
}

/** One day of the plan: its meals, and a way to add one at each moment. */
export function DayCard({ place, today, meals, drafts }: DayCardProps) {
  const label = dayLabel(place.day, today)
  return (
    <Card id={`day-${place.day}`} className="scroll-mt-4">
      <SectionHeading
        actions={
          <Button asChild variant="ghost">
            <a href={addMealHref(place, WHOLE_DAY)} aria-label={`Fill ${label}`}>
              Fill day
            </a>
          </Button>
        }
      >
        {place.day === today ? `Today, ${label}` : label}
      </SectionHeading>
      {SLOTS.map((slot) => (
        <section key={slot} className="border-t border-border py-1">
          <SectionHeading
            level="eyebrow"
            actions={
              <Button asChild variant="ghost" size="icon">
                <a
                  href={addMealHref(place, slot)}
                  aria-label={`Add to ${label}, ${SLOT_LABELS[slot].toLowerCase()}`}
                >
                  <Plus aria-hidden className="size-4" />
                </a>
              </Button>
            }
          >
            {SLOT_LABELS[slot]}
          </SectionHeading>
          <ul>
            {meals
              .filter((meal) => meal.slot === slot)
              .map((meal) => (
                <MealRow key={meal.id} place={place} meal={meal} drafts={drafts} />
              ))}
          </ul>
        </section>
      ))}
    </Card>
  )
}
