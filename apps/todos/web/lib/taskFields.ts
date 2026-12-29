import type { Schemas } from './api.server'
import { text } from './forms'

type TaskFields = Schemas['TaskFields']

/** The fields of a task that someone can change. */
export function fieldsOf(task: Schemas['Task']): TaskFields {
  const { title, description, projectId, dueDate, deadline, priority, recur, labelIds, sectionId } =
    task
  return { title, description, projectId, dueDate, deadline, priority, recur, labelIds, sectionId }
}

/** The task's form, as the browser sends it. An empty field is left out. */
export function readTaskFields(form: FormData): TaskFields {
  const filled = (key: string) => text(form, key) || undefined
  return {
    title: text(form, 'title'),
    description: filled('description'),
    projectId: filled('project'),
    dueDate: filled('due'),
    deadline: filled('deadline'),
    priority: Number(text(form, 'priority')) || 0,
    recur: filled('recur'),
    labelIds: form.getAll('label').filter((id) => typeof id === 'string'),
    sectionId: filled('section')
  }
}
