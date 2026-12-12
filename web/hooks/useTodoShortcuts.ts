import { useEffect, useRef } from 'react'
import { useRouter } from '@/hooks/navigation'
import { resolveShortcut, type ShortcutAction } from '@/lib/todos/keymap'

const GO_HREF = { goInbox: '/todos', goToday: '/todos/today', goUpcoming: '/todos/upcoming' }

type TaskAction = Exclude<ShortcutAction, keyof typeof GO_HREF>

/**
 * Todoist-style keys for a todos page. Navigation is built in; `onAction` gets the rest.
 * Pass `enabled: false` while a sheet is open.
 */
export function useTodoShortcuts(
  enabled: boolean,
  onAction: (action: TaskAction, event: KeyboardEvent) => void
) {
  const router = useRouter()
  const handler = useRef(onAction)
  useEffect(() => {
    handler.current = onAction
  })

  useEffect(() => {
    if (!enabled) return
    let pendingG = false
    const onKeyDown = (e: KeyboardEvent) => {
      const result = resolveShortcut(e, pendingG)
      pendingG = result.pendingG
      const { action } = result
      if (!action) return
      e.preventDefault()
      if (action === 'goInbox' || action === 'goToday' || action === 'goUpcoming') {
        router.push(GO_HREF[action])
        return
      }
      handler.current(action, e)
    }
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  }, [enabled, router])
}
