import { emptyItem, emptyModule, emptyResource, type PathDraft } from './draft'

/** What a link can lead to. */
export type Kind = 'book' | 'feed'

/**
 * A row that can have a link: a step, as "i-0-1" for the second of the first module, or
 * a resource, as "r-0".
 */
export type Target = string

export const itemTarget = (module: number, item: number): Target => `i-${module}-${item}`
export const resourceTarget = (resource: number): Target => `r-${resource}`

const without = <T>(rows: T[], at: number) => rows.filter((_, i) => i !== at)

/** Adds or removes a row; `edit` is the intent of the button, as "remove-item:0:1". */
export function changeRows(draft: PathDraft, edit: string): PathDraft {
  const [action, ...at] = edit.split(':')
  const [first, second] = at.map(Number)
  const { modules, resources } = draft
  const inModule = (change: (items: PathDraft['modules'][number]) => typeof items) =>
    modules.map((m, i) => (i === first ? change(m) : m))

  switch (action) {
    case 'add-module':
      return { ...draft, modules: [...modules, emptyModule()] }
    case 'remove-module':
      return { ...draft, modules: without(modules, first) }
    case 'add-item':
      return {
        ...draft,
        modules: inModule((m) => ({ ...m, items: [...m.items, emptyItem()] }))
      }
    case 'remove-item':
      return {
        ...draft,
        modules: inModule((m) => ({ ...m, items: without(m.items, second) }))
      }
    case 'add-resource':
      return { ...draft, resources: [...resources, emptyResource()] }
    case 'remove-resource':
      return { ...draft, resources: without(resources, first) }
    default:
      throw new Response(null, { status: 400 })
  }
}

type Link = { id: string; title: string }

const NONE: Link = { id: '', title: '' }

/**
 * Links a row to a book or a feed item, or unlinks it without a link. A step only takes a
 * book, and starts over with it; a resource has one link of either kind.
 */
export function setLink(draft: PathDraft, target: Target, kind: Kind, link = NONE): PathDraft {
  const [row, first, second] = target.split('-')
  if (row === 'i') {
    const modules = draft.modules.map((m, i) => ({
      ...m,
      items: m.items.map((item, j) =>
        i === Number(first) && j === Number(second)
          ? {
              ...item,
              bookId: link.id,
              bookTitle: link.title,
              completed: link.id ? false : item.completed
            }
          : item
      )
    }))
    return { ...draft, modules }
  }
  const book = kind === 'book' ? link : NONE
  const feed = kind === 'feed' ? link : NONE
  const resources = draft.resources.map((r, i) =>
    i === Number(first)
      ? { ...r, bookId: book.id, bookTitle: book.title, feedId: feed.id, feedTitle: feed.title }
      : r
  )
  return { ...draft, resources }
}
