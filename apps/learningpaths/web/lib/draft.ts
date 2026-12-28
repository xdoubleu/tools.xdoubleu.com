import type { Schemas } from './api.server'

/** A step as it is in the form. */
export interface ItemDraft {
  type: string
  description: string
  completed: boolean
  due: string
  bookId: string
  bookTitle: string
}

export interface ModuleDraft {
  title: string
  /** The quiz can't be changed here; it travels along so that saving keeps it. */
  quiz: string
  items: ItemDraft[]
}

export interface ResourceDraft {
  text: string
  bookId: string
  bookTitle: string
  feedId: string
  feedTitle: string
}

/** How often the reminder of one type of step comes back. */
export interface Schedule {
  type: string
  due: string
}

export interface PathDraft {
  title: string
  goal: string
  routine: string
  schedules: Schedule[]
  modules: ModuleDraft[]
  resources: ResourceDraft[]
}

export const emptyItem = (): ItemDraft => ({
  type: '',
  description: '',
  completed: false,
  due: '',
  bookId: '',
  bookTitle: ''
})

export const emptyModule = (): ModuleDraft => ({ title: '', quiz: '', items: [emptyItem()] })

export const emptyResource = (): ResourceDraft => ({
  text: '',
  bookId: '',
  bookTitle: '',
  feedId: '',
  feedTitle: ''
})

export const newDraft = (): PathDraft => ({
  title: '',
  goal: '',
  routine: '',
  schedules: [],
  modules: [emptyModule()],
  resources: [emptyResource()]
})

// A title to show for a link whose app doesn't say what it is.
const UNNAMED = { book: 'A linked book', feed: 'A linked article' }

const itemOf = (item: Schemas['Item']): ItemDraft => ({
  type: item.type,
  description: item.description,
  completed: item.completed,
  due: item.due,
  bookId: item.linkedBookId ?? '',
  bookTitle: item.linkedBook?.title ?? (item.linkedBookId ? UNNAMED.book : '')
})

const moduleOf = (module: Schemas['Module']): ModuleDraft => ({
  title: module.title,
  quiz: module.quiz.length ? JSON.stringify(module.quiz) : '',
  items: module.items.length ? module.items.map(itemOf) : [emptyItem()]
})

const resourceOf = (resource: Schemas['Resource']): ResourceDraft => ({
  text: resource.text,
  bookId: resource.linkedBookId ?? '',
  bookTitle: resource.linkedBook?.title ?? (resource.linkedBookId ? UNNAMED.book : ''),
  feedId: resource.linkedFeedItemId ?? '',
  feedTitle: resource.linkedFeedItem?.title ?? (resource.linkedFeedItemId ? UNNAMED.feed : '')
})

export const draftOf = (path: Schemas['Path']): PathDraft => ({
  title: path.title,
  goal: path.goal,
  routine: path.routine,
  schedules: Object.entries(path.reminderSchedules).map(([type, due]) => ({ type, due })),
  modules: path.modules.length ? path.modules.map(moduleOf) : [emptyModule()],
  resources: path.resources.length ? path.resources.map(resourceOf) : [emptyResource()]
})

const normalized = (type: string) => type.trim().toLowerCase()

/** Each type of step once, in first-use order, and then those that only have a schedule. */
export function scheduleTypes(draft: PathDraft): Schedule[] {
  const saved = new Map(draft.schedules.map(({ type, due }) => [normalized(type), due]))
  const used = draft.modules.flatMap((m) => m.items.map((i) => normalized(i.type)))
  return [...new Set([...used, ...saved.keys()])]
    .filter(Boolean)
    .map((type) => ({ type, due: saved.get(type) ?? '' }))
}

const isQuiz = (value: unknown): value is Schemas['Question'][] => Array.isArray(value)

/** The quiz as it travelled along in the form; the API refuses one that isn't right. */
function quizOf(sent: string): Schemas['Question'][] {
  const value: unknown = JSON.parse(sent)
  if (!isQuiz(value)) throw new Response(null, { status: 400 })
  return value
}

const writtenItems = (module: ModuleDraft) => module.items.filter((i) => i.description)

/** Why the draft can't be saved yet, or nothing. */
export function problemOf(draft: PathDraft): string | undefined {
  if (!draft.title) return 'Give the path a title.'
  if (draft.modules.some((m) => !m.title && writtenItems(m).length)) {
    return 'Give every module with steps a title.'
  }
  return undefined
}

/** What the API gets of the form; what was left empty is left out. */
export const pathBody = (draft: PathDraft): Schemas['PathFields'] => ({
  title: draft.title,
  goal: draft.goal,
  routine: draft.routine,
  reminderSchedules: Object.fromEntries(scheduleTypes(draft).map(({ type, due }) => [type, due])),
  modules: draft.modules
    .filter((m) => m.title)
    .map((m) => ({
      title: m.title,
      ...(m.quiz && { quiz: quizOf(m.quiz) }),
      items: writtenItems(m).map((i) => ({
        type: i.type,
        description: i.description,
        completed: i.completed,
        ...(i.due && { due: i.due }),
        ...(i.bookId && { linkedBookId: i.bookId })
      }))
    })),
  resources: draft.resources
    .filter((r) => r.text || r.bookId || r.feedId)
    .map((r) => ({
      text: r.text,
      ...(r.bookId && { linkedBookId: r.bookId }),
      ...(r.feedId && { linkedFeedItemId: r.feedId })
    }))
})
