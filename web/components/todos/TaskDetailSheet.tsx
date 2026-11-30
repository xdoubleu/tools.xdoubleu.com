import { useState, type FormEvent } from 'react'
import type { Label as TodoLabel, Project, Task } from '@/lib/gen/todos/v1/todos_pb'
import { useTodoActions } from '@/hooks/useTodos'
import { PRIORITIES } from '@/lib/todos/format'
import SubtaskList from '@/components/todos/SubtaskList'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { DateInput } from '@/components/ui/date-input'
import {
  ConfirmDialog,
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { SectionHeading } from '@/components/ui/section-heading'
import { Select } from '@/components/ui/select'
import { Textarea } from '@/components/ui/textarea'
import { TogglePill } from '@/components/ui/toggle-pill'

interface TaskDetailSheetProps {
  task: Task
  projects: Project[]
  labels: TodoLabel[]
  onClose: () => void
}

export default function TaskDetailSheet({ task, projects, labels, onClose }: TaskDetailSheetProps) {
  const { updateTask, deleteTask } = useTodoActions()
  const [title, setTitle] = useState(task.title)
  const [description, setDescription] = useState(task.description)
  const [projectId, setProjectId] = useState(task.projectId)
  const [dueDate, setDueDate] = useState(task.dueDate)
  const [deadline, setDeadline] = useState(task.deadline)
  const [priority, setPriority] = useState(task.priority)
  const [recur, setRecur] = useState(task.recur)
  const [labelIds, setLabelIds] = useState(task.labelIds)
  const [pending, setPending] = useState(false)
  const [error, setError] = useState('')
  const [confirmDelete, setConfirmDelete] = useState(false)

  const toggleLabel = (id: string) =>
    setLabelIds((ids) => (ids.includes(id) ? ids.filter((i) => i !== id) : [...ids, id]))

  const save = async (e: FormEvent) => {
    e.preventDefault()
    if (!title.trim()) return
    setPending(true)
    setError('')
    try {
      await updateTask({
        id: task.id,
        title: title.trim(),
        description,
        projectId,
        dueDate,
        deadline,
        priority,
        recur,
        labelIds
      })
      onClose()
    } catch {
      setError('Could not save the task.')
    } finally {
      setPending(false)
    }
  }

  const remove = async () => {
    setPending(true)
    try {
      await deleteTask(task.id)
      onClose()
    } catch {
      setConfirmDelete(false)
      setError('Could not delete the task.')
    } finally {
      setPending(false)
    }
  }

  return (
    <>
      <Dialog open onOpenChange={(open) => !open && onClose()}>
        <DialogContent className="overflow-y-auto">
          <form onSubmit={save} className="space-y-4">
            <DialogHeader>
              <DialogTitle>Task</DialogTitle>
              <DialogClose />
            </DialogHeader>
            <DialogDescription className="sr-only">
              Edit the task and its subtasks.
            </DialogDescription>
            <Field label="Title" htmlFor="task-title">
              <Input id="task-title" value={title} onChange={(e) => setTitle(e.target.value)} />
            </Field>
            <Field label="Notes" htmlFor="task-notes">
              <Textarea
                id="task-notes"
                rows={3}
                value={description}
                onChange={(e) => setDescription(e.target.value)}
              />
            </Field>
            <Field label="Project" htmlFor="task-project">
              <Select
                id="task-project"
                value={projectId}
                onChange={(e) => setProjectId(e.target.value)}
              >
                <option value="">Inbox</option>
                {projects.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Due" htmlFor="task-due">
              <DateInput id="task-due" value={dueDate} onChange={setDueDate} />
            </Field>
            <Field label="Deadline" htmlFor="task-deadline">
              <DateInput id="task-deadline" value={deadline} onChange={setDeadline} />
            </Field>
            <Field label="Priority" htmlFor="task-priority">
              <Select
                id="task-priority"
                value={priority}
                onChange={(e) => setPriority(Number(e.target.value))}
              >
                {PRIORITIES.map((p) => (
                  <option key={p.value} value={p.value}>
                    {p.label}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label="Repeats" htmlFor="task-recur" hint="For example “every week”.">
              <Input id="task-recur" value={recur} onChange={(e) => setRecur(e.target.value)} />
            </Field>
            {labels.length > 0 && (
              <div className="space-y-2">
                <SectionHeading level="eyebrow">Labels</SectionHeading>
                <div className="flex flex-wrap gap-2">
                  {labels.map((l) => (
                    <TogglePill
                      key={l.id}
                      label={l.name}
                      active={labelIds.includes(l.id)}
                      onClick={() => toggleLabel(l.id)}
                    />
                  ))}
                </div>
              </div>
            )}
            <div className="space-y-2">
              <SectionHeading level="eyebrow">Subtasks</SectionHeading>
              <SubtaskList task={task} />
            </div>
            {error && <Alert tone="danger">{error}</Alert>}
            <DialogFooter>
              <Button type="button" variant="destructive" onClick={() => setConfirmDelete(true)}>
                Delete
              </Button>
              <Button type="submit" disabled={pending || !title.trim()}>
                {pending ? 'Saving…' : 'Save'}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={setConfirmDelete}
        title="Delete task?"
        description="The task and its subtasks are removed for good."
        confirmLabel="Delete"
        pendingLabel="Deleting…"
        destructive
        pending={pending}
        onConfirm={() => void remove()}
      />
    </>
  )
}
