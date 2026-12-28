import { data, redirect } from 'react-router'
import { accepted, answered, type Visit } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { pathsApi, type Schemas } from './api.server'
import { pathBody, problemOf, type PathDraft } from './draft'
import { readDraft } from './draftForm'
import { changeRows, setLink, type Kind, type Target } from './edits'

/** The search for something to link, under one row of the form. */
export interface Finding {
  kind: Kind
  target: Target
  query: string
  /** Nothing before the first search. */
  found?: Schemas['Choice'][]
  failed?: boolean
}

export interface Attempt {
  draft: PathDraft
  finding?: Finding
  error?: string
}

const REFUSED =
  'Could not save the path. Check that nothing is very long and that every link still exists.'

async function search(visit: Visit, finding: Finding): Promise<Finding> {
  const params = { query: { query: finding.query } }
  const api = pathsApi(visit)
  const answer =
    finding.kind === 'book'
      ? await api.GET('/learningpaths/books', { params })
      : await api.GET('/learningpaths/feed-items', { params })
  if (answer.data) return { ...finding, found: answer.data }
  return { ...finding, failed: true }
}

const findingOf = (form: FormData): Finding => {
  const [kind, target] = text(form, 'finding').split(':')
  return { kind: kind === 'feed' ? 'feed' : 'book', target, query: text(form, 'query') }
}

/** What a button of the form does besides saving. */
async function edit(visit: Visit, form: FormData, draft: PathDraft, intent: string) {
  const [action, ...args] = intent.split(':')
  const finding = findingOf(form)
  switch (action) {
    case 'refresh':
    case 'close':
      return { draft }
    case 'find': {
      const [kind, target] = args
      const found: Finding = { kind: kind === 'feed' ? 'feed' : 'book', target, query: '' }
      return { draft, finding: await search(visit, found) }
    }
    case 'search':
      return { draft, finding: await search(visit, finding) }
    case 'pick': {
      const link = { id: args[0], title: text(form, `hit.${args[0]}`) }
      return { draft: setLink(draft, finding.target, finding.kind, link) }
    }
    case 'unlink':
      return { draft: setLink(draft, args[0], 'book') }
    default:
      return { draft: changeRows(draft, intent) }
  }
}

/**
 * Handles the form of a path: a button that changes the form sends it back, and saving
 * writes it, over the path with this ID or as a new one.
 */
export async function savePath(visit: Visit, id?: string) {
  const form = await visit.request.formData()
  const draft = readDraft(form)
  // Enter in the search field sends no button that says so.
  const intent = text(form, 'intent') || (text(form, 'query') ? 'search' : 'save')
  if (intent !== 'save') return data<Attempt>(await edit(visit, form, draft, intent))

  const problem = problemOf(draft)
  if (problem) return data<Attempt>({ draft, error: problem }, 400)
  const api = pathsApi(visit)
  const body = pathBody(draft)
  if (id) {
    const answer = await api.PUT('/learningpaths/paths/{id}', { params: { path: { id } }, body })
    if (answer.response.status === 422) return data<Attempt>({ draft, error: REFUSED }, 400)
    accepted(visit, answer)
    return redirect(`/${id}`)
  }
  const answer = await api.POST('/learningpaths/paths', { body })
  if (answer.response.status === 422) return data<Attempt>({ draft, error: REFUSED }, 400)
  return redirect(`/${answered(visit, answer).id}`)
}
