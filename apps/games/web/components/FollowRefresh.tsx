import { useEffect } from 'react'

/** While someone plays, presses Refresh every minute so new achievements show by themselves. */
export function FollowRefresh() {
  useEffect(() => {
    const timer = setInterval(() => {
      if (document.hidden) return
      const form = document.getElementById('refresh')
      if (form instanceof HTMLFormElement) form.requestSubmit(form.querySelector('button'))
    }, 60_000)
    return () => clearInterval(timer)
  }, [])
  return null
}
