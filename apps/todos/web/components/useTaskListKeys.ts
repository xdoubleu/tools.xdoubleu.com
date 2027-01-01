import { useEffect, useRef, useState } from 'react'

const GO: Partial<Record<string, string>> = { i: '/', t: '/today', u: '/upcoming' }
const TEXT_TAGS = new Set(['INPUT', 'TEXTAREA', 'SELECT'])
const NATIVE_ENTER = new Set(['BUTTON', 'A', 'SUMMARY'])

interface KeyedTask {
  id: string
}

/** Full-page navigation to another session address. */
function defaultNavigate(href: string) {
  window.location.href = href
}

/** Keyboard shortcuts for a list of tasks; returns the selected row's index. */
export function useTaskListKeys(
  tasks: KeyedTask[],
  list: string,
  navigate: (href: string) => void = defaultNavigate
): number {
  const [selected, setSelected] = useState(-1)
  const selectedRef = useRef(-1)

  useEffect(() => {
    selectedRef.current = -1
    setSelected(-1)
    let pendingG = false

    function typing(target: EventTarget | null) {
      return (
        target instanceof HTMLElement && (TEXT_TAGS.has(target.tagName) || target.isContentEditable)
      )
    }

    function select(index: number) {
      if (tasks.length === 0) return
      const next = Math.min(Math.max(index, 0), tasks.length - 1)
      selectedRef.current = next
      setSelected(next)
      const row = document.getElementById(`task-${tasks[next].id}`)
      row?.scrollIntoView?.({ block: 'nearest' })
    }

    function clear() {
      selectedRef.current = -1
      setSelected(-1)
    }

    function move(step: number) {
      if (tasks.length === 0) return
      if (selectedRef.current < 0) select(step > 0 ? 0 : tasks.length - 1)
      else select(selectedRef.current + step)
    }

    function complete(index: number) {
      const row = document.getElementById(`task-${tasks[index].id}`)
      const button = row?.querySelector<HTMLButtonElement>('button[value="complete"]')
      if (button?.form) button.form.requestSubmit(button)
    }

    function open(index: number) {
      const task = tasks[index]
      if (task) navigate(`/task/${task.id}?from=${encodeURIComponent(list)}`)
    }

    function onKey(event: KeyboardEvent) {
      if (event.ctrlKey || event.metaKey || event.altKey || typing(event.target)) {
        pendingG = false
        return
      }
      const key = event.key
      const go = GO[key]
      if (pendingG && go) {
        pendingG = false
        event.preventDefault()
        navigate(go)
        return
      }
      pendingG = key === 'g'
      if (pendingG) return
      if (key === 'q') {
        event.preventDefault()
        const quick = document.getElementById('quick-add')
        if (quick instanceof HTMLInputElement) quick.focus()
        else navigate('/new')
      } else if (key === '?') {
        event.preventDefault()
        navigate('/help')
      } else if (key === 'j' || key === 'ArrowDown') {
        event.preventDefault()
        move(1)
      } else if (key === 'k' || key === 'ArrowUp') {
        event.preventDefault()
        move(-1)
      } else if (key === 'Escape') {
        clear()
      } else if (key === 'Enter') {
        if (event.target instanceof HTMLElement && NATIVE_ENTER.has(event.target.tagName)) return
        if (selectedRef.current < 0) return
        event.preventDefault()
        open(selectedRef.current)
      } else if (key === 'e') {
        if (selectedRef.current < 0) return
        event.preventDefault()
        complete(selectedRef.current)
      }
    }

    document.addEventListener('keydown', onKey)
    return () => document.removeEventListener('keydown', onKey)
  }, [tasks, list, navigate])

  return selected
}
