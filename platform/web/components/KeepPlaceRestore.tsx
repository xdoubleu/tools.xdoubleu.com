import { useEffect } from 'react'
import { restorePlace } from '../lib/keepPlace'

/** Brings the visitor back to where a form sent them from. */
export function KeepPlaceRestore() {
  useEffect(() => restorePlace(), [])
  return null
}
