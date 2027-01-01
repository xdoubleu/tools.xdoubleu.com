import { useEffect } from 'react'

/** Tells the page's plain enhancement scripts hydration is done, so they never change the DOM React is hydrating. */
export function HydrationSignal() {
  useEffect(() => {
    document.documentElement.dataset.hydrated = 'true'
    window.dispatchEvent(new Event('rr-hydrated'))
  }, [])
  return null
}
