import { useRef, useState, type DragEvent } from 'react'
import { CalendarPlus, Pencil, Plus } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { SectionHeading } from '@/components/ui/section-heading'
import { cn } from '@/lib/cn'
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
  type Place,
  type Slot
} from '../lib/plan'

interface WeekGridProps {
  plan: string
  from: string
  today: string
  days: string[]
  meals: Meal[]
  /** The IDs of the recipes that are drafts. */
  drafts: string[]
}

interface MealChipProps {
  meal: Meal
  place: Place
  drafts: string[]
  dragging: boolean
  onDragStart: (event: DragEvent<HTMLLIElement>, meal: Meal) => void
  onDragEnd: () => void
}

function MealChip({ meal, place, drafts, dragging, onDragStart, onDragEnd }: MealChipProps) {
  const name = mealName(meal)
  return (
    <li
      draggable
      onDragStart={(event) => onDragStart(event, meal)}
      onDragEnd={onDragEnd}
      className={cn(
        'flex min-w-0 cursor-grab items-start gap-1 rounded-lg bg-accent/10 px-1 py-0.5 active:cursor-grabbing',
        dragging && 'opacity-50'
      )}
    >
      <div className="min-w-0 flex-1 break-words [overflow-wrap:anywhere]">
        {meal.recipeId ? (
          <Button
            asChild
            variant="link"
            className="w-full max-w-full flex-wrap justify-start gap-x-1 whitespace-normal text-left text-sm sm:min-h-0"
          >
            <a href={`/recipes/${meal.recipeId}?servings=${meal.servings}`}>
              <span className="min-w-0 break-words [overflow-wrap:anywhere]">{name}</span>{' '}
              <span className="shrink-0 text-xs font-normal text-muted">
                {pluralize(meal.servings, 'serving')}
              </span>
            </a>
          </Button>
        ) : (
          <p className="break-words text-sm [overflow-wrap:anywhere]">{name}</p>
        )}
        <div className="flex flex-wrap gap-1">
          {meal.recipeId && drafts.includes(meal.recipeId) && <Badge variant="warn">Draft</Badge>}
          {meal.event && <Badge variant="secondary">Event</Badge>}
        </div>
      </div>
      <Button asChild variant="ghost" size="iconSm" className="shrink-0">
        <a href={mealHref(place, meal.id)} aria-label={`Change ${name}`}>
          <Pencil aria-hidden className="size-3" />
        </a>
      </Button>
    </li>
  )
}

function setField(form: HTMLFormElement, name: string, value: string) {
  const field = form.elements.namedItem(name)
  if (field instanceof HTMLInputElement) field.value = value
}

/** The week on a computer: days next to each other, with meals dragged to another moment. */
export function WeekGrid({ plan, from, today, days, meals, drafts }: WeekGridProps) {
  const [dragging, setDragging] = useState<string | null>(null)
  const [over, setOver] = useState<string | null>(null)
  const moveForm = useRef<HTMLFormElement>(null)
  const keyOf = (day: string, slot: Slot) => `${day}-${slot}`

  function startDrag(event: DragEvent<HTMLLIElement>, meal: Meal) {
    setDragging(meal.id)
    if (event.dataTransfer) {
      event.dataTransfer.effectAllowed = 'move'
      event.dataTransfer.setData('text/plain', meal.id)
    }
  }

  function endDrag() {
    setDragging(null)
    setOver(null)
  }

  function overCell(event: DragEvent<HTMLDivElement>, key: string) {
    if (!dragging) return
    event.preventDefault()
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'
    if (over !== key) setOver(key)
  }

  function dropCell(event: DragEvent<HTMLDivElement>, day: string, slot: Slot) {
    if (!dragging) return
    event.preventDefault()
    const meal = meals.find((one) => one.id === dragging)
    setDragging(null)
    setOver(null)
    if (!meal || (meal.day === day && meal.slot === slot)) return
    const form = moveForm.current
    if (!form) return
    setField(form, 'meal', meal.id)
    setField(form, 'day', day)
    setField(form, 'slot', slot)
    form.requestSubmit()
  }

  return (
    <div className="hidden overflow-x-auto sm:block" data-week-grid>
      <form ref={moveForm} method="post" className="hidden">
        <Input type="hidden" name="plan" value={plan} readOnly />
        <Input type="hidden" name="from" value={from} readOnly />
        <Input type="hidden" name="intent" value="move" readOnly />
        <Input type="hidden" name="meal" readOnly />
        <Input type="hidden" name="day" readOnly />
        <Input type="hidden" name="slot" readOnly />
      </form>
      <div
        className="grid gap-1.5 text-sm"
        style={{ gridTemplateColumns: 'minmax(4.5rem, auto) repeat(7, minmax(7.5rem, 1fr))' }}
      >
        <div />
        {days.map((day) => {
          const label = dayLabel(day, today)
          return (
            <div key={day} className="flex min-w-0 flex-col items-center gap-0.5 py-1 text-center">
              <SectionHeading
                level="eyebrow"
                as="h2"
                className={cn('text-center', day === today && 'text-accent')}
              >
                {label}
              </SectionHeading>
              <Button asChild variant="ghost" size="iconSm">
                <a href={addMealHref({ plan, from, day }, WHOLE_DAY)} aria-label={`Fill ${label}`}>
                  <CalendarPlus aria-hidden className="size-4" />
                </a>
              </Button>
            </div>
          )
        })}
        {SLOTS.map((slot) => (
          <div key={slot} className="contents">
            <div className="flex items-center pr-2 text-sm font-medium text-muted">
              {SLOT_LABELS[slot]}
            </div>
            {days.map((day) => {
              const key = keyOf(day, slot)
              const place: Place = { plan, from, day }
              const label = dayLabel(day, today)
              return (
                <div key={key} className="min-w-0">
                  <Card
                    variant="inset"
                    padding="sm"
                    data-day={day}
                    data-slot={slot}
                    onDragOver={(event) => overCell(event, key)}
                    onDrop={(event) => dropCell(event, day, slot)}
                    className={cn(
                      'flex h-full min-h-12 min-w-0 flex-col gap-1',
                      over === key && 'border-accent bg-accent/10'
                    )}
                  >
                    <ul className="min-w-0 space-y-1">
                      {meals
                        .filter((meal) => meal.day === day && meal.slot === slot)
                        .map((meal) => (
                          <MealChip
                            key={meal.id}
                            meal={meal}
                            place={place}
                            drafts={drafts}
                            dragging={dragging === meal.id}
                            onDragStart={(event, one) => startDrag(event, one)}
                            onDragEnd={endDrag}
                          />
                        ))}
                    </ul>
                    <Button asChild variant="ghost" size="iconSm" className="self-start">
                      <a
                        href={addMealHref(place, slot)}
                        aria-label={`Add to ${label}, ${SLOT_LABELS[slot].toLowerCase()}`}
                      >
                        <Plus aria-hidden className="size-4" />
                      </a>
                    </Button>
                  </Card>
                </div>
              )
            })}
          </div>
        ))}
      </div>
    </div>
  )
}
