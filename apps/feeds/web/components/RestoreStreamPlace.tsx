import { useEffect } from 'react'
import { takeStreamPlace } from '../lib/streamPlace'

/** Puts the visitor back where they were in the stream after reading an item. */
export function RestoreStreamPlace() {
  useEffect(() => {
    const place = takeStreamPlace()
    if (place) scrollTo(0, place.y)
  }, [])
  return null
}
