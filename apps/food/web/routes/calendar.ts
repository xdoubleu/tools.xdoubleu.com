import type { LoaderFunctionArgs } from 'react-router'
import { fileOf } from '@platform/lib/api.server'
import { refuse } from '../lib/api.server'

/** A meal plan for calendar apps, which can't sign in: the secret in the address is the way in. */
export function loader({ params: { file = '' } }: LoaderFunctionArgs) {
  if (!/^[\da-f-]{36}\.ics$/.test(file)) refuse(404)
  return fileOf(`/mealplans/ical/${file}`, ['Content-Type', 'Content-Disposition'])
}
