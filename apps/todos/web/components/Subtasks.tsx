import { Circle, CircleCheck } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { RemoveButton } from '@/components/ui/remove-button'
import { SectionHeading } from '@/components/ui/section-heading'
import { cn } from '@/lib/cn'
import type { Schemas } from '../lib/api.server'

type Subtask = Schemas['Subtask']

type SubtaskRowProps = { subtask: Subtask }

function SubtaskRow({ subtask: { id, title, done } }: SubtaskRowProps) {
  const Icon = done ? CircleCheck : Circle
  return (
    <GroupedListItem className="p-0">
      <form method="post" className="flex min-w-0 flex-1 items-center gap-1 px-1">
        <Input type="hidden" name="subtask" value={id} readOnly />
        <Input type="hidden" name="title" value={title} readOnly />
        <Input type="hidden" name="anchor" value="subtasks" readOnly />
        <Button
          type="submit"
          name="intent"
          value={done ? 'reopen-subtask' : 'complete-subtask'}
          variant="ghost"
          size="icon"
          aria-label={`${done ? 'Reopen' : 'Complete'} ${title}`}
          className="shrink-0"
        >
          <Icon aria-hidden className="size-6 text-muted" />
        </Button>
        <span className={cn('min-w-0 flex-1 break-words', done && 'text-muted line-through')}>
          {title}
        </span>
        <RemoveButton
          type="submit"
          name="intent"
          value="remove-subtask"
          aria-label={`Remove ${title}`}
        />
      </form>
    </GroupedListItem>
  )
}

type SubtasksProps = { subtasks: Subtask[] }

/** The steps of a task. Each button is saved right away. */
export function Subtasks({ subtasks }: SubtasksProps) {
  return (
    <section className="space-y-3">
      <SectionHeading id="subtasks">Subtasks</SectionHeading>
      {subtasks.length > 0 && (
        <GroupedList aria-label="Subtasks">
          {subtasks.map((subtask) => (
            <SubtaskRow key={subtask.id} subtask={subtask} />
          ))}
        </GroupedList>
      )}
      <form method="post" className="flex gap-2">
        {/* Back in the field, ready for the next one. */}
        <Input type="hidden" name="anchor" value="new-subtask" readOnly />
        <Input
          id="new-subtask"
          name="title"
          aria-label="New subtask"
          placeholder="Add a subtask"
          maxLength={500}
          autoComplete="off"
          className="scroll-mt-[40dvh]"
          required
        />
        <Button type="submit" variant="secondary" name="intent" value="add-subtask">
          Add
        </Button>
      </form>
    </section>
  )
}
