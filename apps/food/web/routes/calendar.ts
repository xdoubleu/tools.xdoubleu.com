import type { LoaderFunctionArgs } from 'react-router'
import { fileOf } from '@platform/lib/api.server'
import { refuse } from '../lib/api.server'

/** A meal plan for calendar apps: the visitor's calendar key was checked by the gateway. */
export function loader(visit: LoaderFunctionArgs) {
  const { file = '' } = visit.params
  if (!/^[\da-f-]{36}\.ics$/.test(file)) refuse(404)
  return fileOf(visit, `/mealplans/ical/${file}`, ['Content-Type', 'Content-Disposition'])
}
