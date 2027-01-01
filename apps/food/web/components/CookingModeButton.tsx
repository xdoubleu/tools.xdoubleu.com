import { useCallback, useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'

/** Keeps the screen on while cooking; hidden where the browser can't. */
export function CookingModeButton() {
  const [shown, setShown] = useState(false)
  const [on, setOn] = useState(false)
  const onRef = useRef(false)
  const lockRef = useRef<WakeLockSentinel | null>(null)

  const ask = useCallback(async () => {
    try {
      const given = await navigator.wakeLock.request('screen')
      lockRef.current = given
      if (!onRef.current) await given.release()
    } catch {
      onRef.current = false
      setOn(false)
    }
  }, [])

  useEffect(() => {
    if (!navigator.wakeLock) return
    setShown(true)
    const onVisibility = () => {
      if (onRef.current && !document.hidden) void ask()
    }
    document.addEventListener('visibilitychange', onVisibility)
    return () => document.removeEventListener('visibilitychange', onVisibility)
  }, [ask])

  function toggle() {
    const next = !onRef.current
    onRef.current = next
    setOn(next)
    if (next) void ask()
    else if (lockRef.current) void lockRef.current.release()
  }

  return (
    <Button
      type="button"
      id="cooking-mode"
      variant="secondary"
      aria-pressed={on}
      hidden={!shown}
      className="aria-pressed:border-accent aria-pressed:bg-accent/10"
      onClick={toggle}
    >
      Keep screen on
    </Button>
  )
}
