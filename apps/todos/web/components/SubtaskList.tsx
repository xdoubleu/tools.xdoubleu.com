import { useState } from 'react'
import type { Task } from '@/lib/gen/todos/v1/todos_pb'
import { useTodoActions } from '../hooks/useTodos'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { RemoveButton } from '@/components/ui/remove-button'
import { cn } from '@/lib/cn'

type SubtaskListProps = { task: Task }

export default function SubtaskList({ task }: SubtaskListProps) {
  const { createSubtask, updateSubtask, deleteSubtask } = useTodoActions()
  const [title, setTitle] = useState('')

  const add = async () => {
    const trimmed = title.trim()
    if (!trimmed) return
    setTitle('')
    await createSubtask(task.id, trimmed)
  }

  return (
    <div className="space-y-1">
      <ul aria-label="Subtasks">
        {task.subtasks.map((s) => (
          <li key={s.id} className="flex items-center gap-1">
            <Checkbox
              checked={s.done}
              onChange={() => void updateSubtask(s.id, s.title, !s.done)}
              label={<span className="sr-only">Complete {s.title}</span>}
            />
            <span
              className={cn('min-w-0 flex-1 truncate text-sm', s.done && 'text-muted line-through')}
            >
              {s.title}
            </span>
            <RemoveButton
              aria-label={`Remove ${s.title}`}
              onClick={() => void deleteSubtask(s.id)}
            />
          </li>
        ))}
      </ul>
      <div className="flex gap-2">
        <Input
          aria-label="New subtask"
          placeholder="Add a subtask"
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          onKeyDown={(e) => {
            // Inside the task form, so Enter would save the task instead.
            if (e.key !== 'Enter') return
            e.preventDefault()
            void add()
          }}
        />
        <Button
          type="button"
          variant="secondary"
          disabled={!title.trim()}
          onClick={() => void add()}
        >
          Add
        </Button>
      </div>
    </div>
  )
}
