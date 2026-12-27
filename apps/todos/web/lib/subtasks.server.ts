import type { Visit } from '@platform/lib/api.server'
import { accepted, todosApi } from './api.server'
import { text } from './forms'

/** Handles the buttons next to a task's subtasks. */
export async function changeSubtask(visit: Visit, taskId: string, form: FormData) {
  const api = todosApi(visit)
  const params = { path: { id: text(form, 'subtask') } }
  const title = text(form, 'title')
  const setDone = async (done: boolean) =>
    accepted(visit, await api.PUT('/todos/subtasks/{id}', { params, body: { title, done } }))

  switch (text(form, 'intent')) {
    case 'add-subtask': {
      if (!title) return
      const task = { path: { id: taskId } }
      return accepted(
        visit,
        await api.POST('/todos/tasks/{id}/subtasks', { params: task, body: { title } })
      )
    }
    case 'complete-subtask':
      return setDone(true)
    case 'reopen-subtask':
      return setDone(false)
    case 'remove-subtask':
      return accepted(visit, await api.DELETE('/todos/subtasks/{id}', { params }))
    default:
      throw new Response(null, { status: 400 })
  }
}
