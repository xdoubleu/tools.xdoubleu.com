import type { Visit } from '@platform/lib/api.server'
import { accepted, todosApi } from './api.server'
import { text } from './forms'

export type TagKind = 'project' | 'label'

/** The addresses of projects and of labels, which work the same. */
const ADDRESS = {
  project: { all: '/todos/projects', one: '/todos/projects/{id}' },
  label: { all: '/todos/labels', one: '/todos/labels/{id}' }
} as const

/** Handles the forms for projects and labels. Tells what is wrong with the name, if anything. */
export async function changeTag(visit: Visit, kind: TagKind, form: FormData): Promise<string> {
  const api = todosApi(visit)
  const { all, one } = ADDRESS[kind]
  const params = { path: { id: text(form, 'id') } }
  const intent = text(form, 'intent')
  if (intent === 'delete') {
    accepted(visit, await api.DELETE(one, { params }))
    return ''
  }

  const body = { name: text(form, 'name'), color: text(form, 'color') }
  if (!body.name) return `Give the ${kind} a name.`
  const answer = await (intent === 'rename'
    ? api.PUT(one, { params, body })
    : api.POST(all, { body }))
  if (answer.response.status === 409) return `There already is a ${kind} called “${body.name}”.`
  if (answer.response.status === 422) return `Could not save the ${kind}. Try a shorter name.`
  accepted(visit, answer)
  return ''
}
