import { text } from '@platform/lib/forms'
import type { ItemDraft, ModuleDraft, PathDraft, ResourceDraft, Schedule } from './draft'

// As many as the API takes; a form that claims more is not read further.
const MOST = 200

const rows = <T>(form: FormData, name: string, row: (at: string) => T): T[] => {
  const count = Math.min(Number(text(form, name)) || 0, MOST)
  return Array.from({ length: count }, (_, i) => row(`${name}.${i}`))
}

const readItem = (form: FormData, at: string): ItemDraft => ({
  type: text(form, `${at}.type`),
  description: text(form, `${at}.description`),
  completed: form.has(`${at}.completed`),
  due: text(form, `${at}.due`),
  bookId: text(form, `${at}.bookId`),
  bookTitle: text(form, `${at}.bookTitle`)
})

const readModule = (form: FormData, at: string): ModuleDraft => ({
  title: text(form, `${at}.title`),
  quiz: text(form, `${at}.quiz`),
  items: rows(form, `${at}.items`, (item) => readItem(form, item))
})

const readResource = (form: FormData, at: string): ResourceDraft => ({
  text: text(form, `${at}.text`),
  bookId: text(form, `${at}.bookId`),
  bookTitle: text(form, `${at}.bookTitle`),
  feedId: text(form, `${at}.feedId`),
  feedTitle: text(form, `${at}.feedTitle`)
})

const readSchedules = (form: FormData): Schedule[] => {
  const dues = form.getAll('schedule.due').map(String)
  return form.getAll('schedule.type').map((type, i) => ({
    type: String(type),
    due: (dues[i] ?? '').trim()
  }))
}

/** The path as the form sent it. */
export const readDraft = (form: FormData): PathDraft => ({
  title: text(form, 'title'),
  goal: text(form, 'goal'),
  routine: text(form, 'routine'),
  schedules: readSchedules(form),
  modules: rows(form, 'modules', (at) => readModule(form, at)),
  resources: rows(form, 'resources', (at) => readResource(form, at))
})
