import { accepted, type Visit } from '@platform/lib/api.server'
import { todosApi } from './api.server'
import { text } from './forms'

/** Handles the forms for a project's sections. Tells what is wrong with the name, if anything. */
export async function changeSection(visit: Visit, form: FormData): Promise<string> {
  const api = todosApi(visit)
  const intent = text(form, 'intent')
  const params = { path: { id: text(form, 'id') } }
  if (intent === 'delete') {
    accepted(visit, await api.DELETE('/todos/sections/{id}', { params }))
    return ''
  }

  const name = text(form, 'name')
  if (!name) return 'Give the section a name.'
  const answer = await (intent === 'rename'
    ? api.PUT('/todos/sections/{id}', { params, body: { name } })
    : api.POST('/todos/sections', { body: { name, projectId: text(form, 'projectId') } }))
  if (answer.response.status === 422) return 'Could not save the section. Try a shorter name.'
  accepted(visit, answer)
  return ''
}
