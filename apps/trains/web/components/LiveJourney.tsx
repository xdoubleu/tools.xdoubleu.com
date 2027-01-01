import { useEffect, useRef, useState, type ReactNode } from 'react'
import { fetchJourneyPage } from '../lib/journeyRefresh'

const EVERY = 30_000

interface LiveJourneyProps {
  live: boolean
  /** The initial "Updated at …" line. */
  updated: string
  children: ReactNode
}

/** Keeps an open live journey up to date, replacing only the parts that changed. */
export function LiveJourney({ live, updated, children }: LiveJourneyProps) {
  const [isLive, setIsLive] = useState(live)
  const [text, setText] = useState(updated)
  const [failed, setFailed] = useState(false)
  const [fresh, setFresh] = useState<string>()
  const journeyRef = useRef<HTMLDivElement>(null)
  const updatedRef = useRef<HTMLParagraphElement>(null)

  useEffect(() => {
    if (!isLive) return
    let busy = false
    function refresh() {
      if (busy || document.hidden || !document.querySelector('#journey[data-live]')) return
      busy = true
      fetchJourneyPage()
        .then((answer) => {
          if (!answer.ok) throw new Error(String(answer.status))
          return answer.text()
        })
        .then((html) => {
          const page = new DOMParser().parseFromString(html, 'text/html')
          const nextUpdated = page.getElementById('journey-updated')
          const nextJourney = page.getElementById('journey')
          if (!nextUpdated || !nextJourney) throw new Error('no journey')
          if (updatedRef.current && !updatedRef.current.isEqualNode(nextUpdated)) {
            setText(nextUpdated.textContent ?? '')
          }
          if (journeyRef.current && !journeyRef.current.isEqualNode(nextJourney)) {
            setFresh(nextJourney.innerHTML)
          }
          setFailed(false)
          if (!nextJourney.hasAttribute('data-live')) setIsLive(false)
        })
        .catch(() => setFailed(true))
        .then(() => {
          busy = false
        })
    }
    const timer = setInterval(refresh, EVERY)
    document.addEventListener('visibilitychange', refresh)
    addEventListener('online', refresh)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', refresh)
      removeEventListener('online', refresh)
    }
  }, [isLive])

  return (
    <>
      <p ref={updatedRef} id="journey-updated" className="text-sm text-muted">
        {`${text}${failed ? ' Could not update since.' : ''}`}
      </p>
      <div
        ref={journeyRef}
        id="journey"
        data-live={isLive || undefined}
        className="space-y-3"
        {...(fresh === undefined ? {} : { dangerouslySetInnerHTML: { __html: fresh } })}
      >
        {fresh === undefined ? children : undefined}
      </div>
    </>
  )
}
