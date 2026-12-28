import { redirect } from 'react-router'
import { accepted, type Visit } from '@platform/lib/api.server'
import { anchor, text } from '@platform/lib/forms'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { todayIn } from '@platform/lib/today'
import { listHref } from '@/lib/listScope'
import { isShared, listQuery, moviesApi } from './api.server'
import { STATUSES } from './format'

const refuse = (): never => {
  throw new Response(null, { status: 400 })
}

const DAY = /^\d{4}-\d{2}-\d{2}$/

/** The day a form sent; none when it is unknown. */
function dayOf(form: FormData) {
  const day = text(form, 'day')
  if (day && !DAY.test(day)) refuse()
  return day ? { day } : {}
}

type Target = { visit: Visit; id: string; form: FormData }

/** Adds, changes or removes a watch of the movie, or of the season the form names. */
async function changeWatch({ visit, id, form }: Target, intent: string) {
  const api = moviesApi(visit)
  const query = listQuery(isShared(visit))
  const index = Number(text(form, 'index'))
  const named = text(form, 'season')
  const body =
    intent === 'watched-today' ? { day: todayIn(visitorTimeZone(visit.request)) } : dayOf(form)
  if (named === '') {
    const one = { params: { path: { id, index }, query } }
    if (intent === 'remove-watch') return api.DELETE('/movies/titles/{id}/watches/{index}', one)
    if (intent === 'edit-watch') {
      return api.PUT('/movies/titles/{id}/watches/{index}', { ...one, body })
    }
    return api.POST('/movies/titles/{id}/watches', { params: { path: { id }, query }, body })
  }
  const season = Number(named)
  const one = { params: { path: { id, season, index }, query } }
  if (intent === 'remove-watch') {
    return api.DELETE('/movies/titles/{id}/seasons/{season}/watches/{index}', one)
  }
  if (intent === 'edit-watch') {
    return api.PUT('/movies/titles/{id}/seasons/{season}/watches/{index}', { ...one, body })
  }
  const params = { path: { id, season }, query }
  return api.POST('/movies/titles/{id}/seasons/{season}/watches', { params, body })
}

async function setStatus({ visit, id, form }: Target) {
  const asked = text(form, 'status')
  const longAgo = asked === 'long-ago'
  const status = longAgo ? 'watched' : (STATUSES.find((one) => one === asked) ?? refuse())
  const params = { path: { id }, query: listQuery(isShared(visit)) }
  const body = { status, unknownDate: longAgo }
  return moviesApi(visit).PUT('/movies/titles/{id}/status', { params, body })
}

async function rate({ visit, id, form }: Target) {
  const rating = Number(text(form, 'rating'))
  const params = { path: { id }, query: listQuery(isShared(visit)) }
  const api = moviesApi(visit)
  if (rating === 0) return api.DELETE('/movies/titles/{id}/rating', { params })
  return api.PUT('/movies/titles/{id}/rating', { params, body: { rating } })
}

async function setSeason({ visit, id, form }: Target, watched: boolean) {
  const path = { id, season: Number(text(form, 'season')) }
  const params = { path, query: listQuery(isShared(visit)) }
  return moviesApi(visit).PUT('/movies/titles/{id}/seasons/{season}/watched', {
    params,
    body: { watched }
  })
}

/** Puts the title on the other list; its rating and dates stay with this one. */
async function copy({ visit, form }: Target) {
  const params = { query: listQuery(!isShared(visit)) }
  const body = {
    type: text(form, 'type') === 'series' ? 'series' : 'movie',
    tmdbId: Number(text(form, 'tmdbId')),
    status: text(form, 'was') === 'watched' ? 'watched' : 'want',
    unknownDate: true
  } as const
  return moviesApi(visit).POST('/movies/titles', { params, body })
}

/** Handles every form on the page of a title. */
export async function changeTitle(visit: Visit, id: string) {
  const form = await visit.request.formData()
  const target = { visit, id, form }
  const intent = text(form, 'intent')
  const shared = isShared(visit)
  const here = listHref(`/${id}`, shared)
  switch (intent) {
    case 'status':
      accepted(visit, await setStatus(target))
      break
    case 'rate':
      accepted(visit, await rate(target))
      break
    case 'tick-season':
    case 'untick-season':
      accepted(visit, await setSeason(target, intent === 'tick-season'))
      break
    case 'watched-today':
    case 'add-watch':
    case 'edit-watch':
    case 'remove-watch':
      accepted(visit, await changeWatch(target, intent))
      break
    case 'copy':
      accepted(visit, await copy(target))
      return redirect(`${here}${shared ? '&' : '?'}copied#copy`)
    case 'delete': {
      const params = { path: { id }, query: listQuery(shared) }
      accepted(visit, await moviesApi(visit).DELETE('/movies/titles/{id}', { params }))
      return redirect(listHref('/', shared))
    }
    default:
      refuse()
  }
  return redirect(here + anchor(form))
}
