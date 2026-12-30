export interface ListLink {
  href: string
  label: string
}

const INBOX: ListLink = { href: '/', label: 'Inbox' }

const BOARD: ListLink = { href: '/board', label: 'Factory board' }

const LISTS: ListLink[] = [
  INBOX,
  { href: '/today', label: 'Today' },
  { href: '/upcoming', label: 'Upcoming' },
  BOARD
]

/**
 * The list of tasks with this address, to go back to. The address comes from the
 * browser, so anything that is no list leads to the Inbox.
 */
export function listAt(path: string): ListLink {
  const tag = /^\/(project|label)\/[\w-]+$/.exec(path)
  if (tag) return { href: path, label: tag[1] === 'project' ? 'Project' : 'Label' }
  return LISTS.find((list) => list.href === path) ?? INBOX
}

/** The list someone came from, by the address of the page they were on. */
export function listBefore(request: Request): ListLink {
  const before = request.headers.get('Referer')
  return listAt(before && URL.canParse(before) ? new URL(before).pathname : '')
}
