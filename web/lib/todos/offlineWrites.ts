import { create, isMessage } from '@bufbuild/protobuf'
import { defineOfflineWrite } from '@/lib/offline/registry'
import {
  ListTasksResponseSchema,
  TaskSchema,
  TodosService,
  type Task
} from '@/lib/gen/todos/v1/todos_pb'

const { method } = TodosService
const REVALIDATE = '/todos/tasks'
// Task lists whose view shows a task with no project, label or date yet.
const ADD_VIEWS = new Set(['inbox', 'all'])

/** Applies `fn` to every task of a cached task list; other keys pass through. */
function onTasks(key: unknown, data: unknown, fn: (tasks: Task[]) => Task[]): unknown {
  if (!Array.isArray(key) || key[0] !== REVALIDATE || !isMessage(data, ListTasksResponseSchema)) {
    return data
  }
  return { ...data, tasks: fn(data.tasks) }
}

export const quickAddWrite = defineOfflineWrite({
  method: method.quickAdd,
  // The server reads the shortcuts, so the placeholder shows the raw text until the refetch. Its id
  // is the client id the server uses, so a refetch while the add is queued never duplicates it.
  apply: (key, data, req) =>
    Array.isArray(key) && ADD_VIEWS.has(String(key[1]))
      ? onTasks(key, data, (tasks) =>
          tasks.some((t) => t.id === req.id)
            ? tasks
            : [...tasks, create(TaskSchema, { id: req.id, title: req.text })]
        )
      : data,
  describe: (req) => `Add “${req.text}”`,
  revalidate: REVALIDATE
})

export const setTaskDoneWrite = defineOfflineWrite({
  method: method.setTaskDone,
  apply: (key, data, req) =>
    onTasks(key, data, (tasks) =>
      tasks.map((t) => (t.id === req.id ? { ...t, done: req.done } : t))
    ),
  describe: (req) => (req.done ? 'Complete a task' : 'Reopen a task'),
  revalidate: REVALIDATE
})

export const updateTaskWrite = defineOfflineWrite({
  method: method.updateTask,
  apply: (key, data, req) =>
    onTasks(key, data, (tasks) =>
      tasks.map((t) =>
        t.id === req.id
          ? {
              ...t,
              title: req.title,
              description: req.description,
              projectId: req.projectId,
              dueDate: req.dueDate,
              priority: req.priority,
              labelIds: req.labelIds,
              deadline: req.deadline,
              recur: req.recur
            }
          : t
      )
    ),
  describe: (req) => `Edit “${req.title}”`,
  revalidate: REVALIDATE
})

export const todoWrites = [quickAddWrite, setTaskDoneWrite, updateTaskWrite]
