import type { MessageInitShape } from '@bufbuild/protobuf'
import useSWR, { mutate } from 'swr'
import { createServiceClient } from '@/lib/client'
import {
  TaskView,
  TodosService,
  type UpdateTaskRequestSchema,
  type ListLabelsResponse,
  type ListProjectsResponse,
  type ListTasksResponse,
  type ParseQuickAddResponse
} from '@/lib/gen/todos/v1/todos_pb'
import { swrKeys } from '@/lib/swrKeys'
import { enqueueWrite, flushOutbox } from '@/lib/offline/outbox'
import { quickAddWrite, setTaskDoneWrite, updateTaskWrite } from '@/lib/todos/offlineWrites'

export type TaskViewName = 'inbox' | 'today' | 'upcoming' | 'done' | 'all'

const VIEWS: Record<TaskViewName, TaskView> = {
  inbox: TaskView.INBOX,
  today: TaskView.TODAY,
  upcoming: TaskView.UPCOMING,
  done: TaskView.DONE,
  all: TaskView.UNSPECIFIED
}

export interface TaskFilter {
  view: TaskViewName
  projectId?: string
  labelId?: string
  /** The caller's local date, YYYY-MM-DD. */
  today: string
}

export function useTasks({ view, projectId = '', labelId = '', today }: TaskFilter) {
  const client = createServiceClient(TodosService)
  return useSWR<ListTasksResponse, Error>(swrKeys.todosTasks(view, projectId, labelId, today), () =>
    client.listTasks({ view: VIEWS[view], projectId, labelId, today })
  )
}

export function useProjects() {
  const client = createServiceClient(TodosService)
  return useSWR<ListProjectsResponse, Error>(swrKeys.todosProjects, () => client.listProjects({}))
}

export function useLabels() {
  const client = createServiceClient(TodosService)
  return useSWR<ListLabelsResponse, Error>(swrKeys.todosLabels, () => client.listLabels({}))
}

/** The live preview of quick-add text; no fetch while the text is blank. */
export function useParsedQuickAdd(text: string, today: string) {
  const client = createServiceClient(TodosService)
  const trimmed = text.trim()
  return useSWR<ParseQuickAddResponse, Error>(
    trimmed ? swrKeys.todosParse(trimmed, today) : null,
    () => client.parseQuickAdd({ text: trimmed, today }),
    { keepPreviousData: true, revalidateOnFocus: false }
  )
}

/** Refreshes every cached task list; a change moves tasks between views. */
export function mutateTodos() {
  return mutate((key) => Array.isArray(key) && key[0] === '/todos/tasks')
}

/** Every todos write, each refreshing the lists it can change. */
export function useTodoActions() {
  const client = createServiceClient(TodosService)
  const tasks = async <T>(call: Promise<T>): Promise<T> => {
    const result = await call
    await mutateTodos()
    return result
  }
  return {
    // The three task writes go through the outbox: shown at once, sent when online.
    quickAdd: async (text: string, today: string) => {
      // A client id makes a replayed add idempotent and lets an offline edit target the new task.
      await enqueueWrite(quickAddWrite, { id: crypto.randomUUID(), text, today })
      await flushOutbox()
      // Quick add creates unknown projects and labels.
      await Promise.all([mutate(swrKeys.todosProjects), mutate(swrKeys.todosLabels)])
    },
    setDone: async (id: string, done: boolean) => {
      await enqueueWrite(setTaskDoneWrite, { id, done })
      await flushOutbox()
    },
    updateTask: async (task: MessageInitShape<typeof UpdateTaskRequestSchema>) => {
      await enqueueWrite(updateTaskWrite, task)
      await flushOutbox()
    },
    deleteTask: (id: string) => tasks(client.deleteTask({ id })),
    createSubtask: (taskId: string, title: string) =>
      tasks(client.createSubtask({ taskId, title, id: crypto.randomUUID() })),
    updateSubtask: (id: string, title: string, done: boolean) =>
      tasks(client.updateSubtask({ id, title, done })),
    deleteSubtask: (id: string) => tasks(client.deleteSubtask({ id })),
    createProject: async (name: string, color: string) => {
      await client.createProject({ id: crypto.randomUUID(), name, color })
      await mutate(swrKeys.todosProjects)
    },
    updateProject: async (id: string, name: string, color: string) => {
      await client.updateProject({ id, name, color })
      await mutate(swrKeys.todosProjects)
    },
    deleteProject: async (id: string) => {
      await client.deleteProject({ id })
      await Promise.all([mutate(swrKeys.todosProjects), mutateTodos()])
    },
    createLabel: async (name: string, color: string) => {
      await client.createLabel({ id: crypto.randomUUID(), name, color })
      await mutate(swrKeys.todosLabels)
    },
    updateLabel: async (id: string, name: string, color: string) => {
      await client.updateLabel({ id, name, color })
      await mutate(swrKeys.todosLabels)
    },
    deleteLabel: async (id: string) => {
      await client.deleteLabel({ id })
      await Promise.all([mutate(swrKeys.todosLabels), mutateTodos()])
    }
  }
}
