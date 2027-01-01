import {
  data,
  redirect,
  useActionData,
  useLoaderData,
  type ActionFunctionArgs,
  type LoaderFunctionArgs
} from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { ChoiceLinks } from '@platform/components/ChoiceLinks'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { accepted, answered } from '@platform/lib/api.server'
import { text } from '@platform/lib/forms'
import { showDateTime } from '@platform/lib/times'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { DetailHeader } from '@/components/ui/detail-header'
import { Input } from '@/components/ui/input'
import { TogglePill } from '@/components/ui/toggle-pill'
import { formatPercent } from '@/lib/format'
import { games } from '../app'
import { Achievements } from '../components/Achievements'
import { FavouriteForm } from '../components/FavouriteForm'
import { FollowRefresh } from '../components/FollowRefresh'
import { GameArt } from '../components/GameArt'
import { gamesApi } from '../lib/api.server'
import { hours } from '../lib/format'
import { address, originOf } from '../lib/library'
import { keepPlaceSubmit } from '@platform/lib/keepPlace'

type Asked = { id?: string }

function idOf({ id = '' }: Asked): number {
  if (!/^\d{1,15}$/.test(id)) throw new Response(null, { status: 404 })
  return Number(id)
}

export async function loader(visit: LoaderFunctionArgs) {
  const params = { path: { id: idOf(visit.params) } }
  const game = answered(visit, await gamesApi(visit).GET('/library/{id}', { params }))
  const asked = new URL(visit.request.url).searchParams
  return {
    game,
    from: asked.get('from') ?? '',
    showCompleted: asked.has('completed'),
    following: asked.has('follow'),
    timeZone: visitorTimeZone(visit.request)
  }
}

export async function action(visit: ActionFunctionArgs) {
  const params = { path: { id: idOf(visit.params) } }
  const form = await visit.request.formData()
  const api = gamesApi(visit)
  const intent = text(form, 'intent')
  switch (intent) {
    case 'favourite':
    case 'unfavourite': {
      const body = { favourite: intent === 'favourite' }
      accepted(visit, await api.PUT('/library/{id}/favourite', { params, body }))
      break
    }
    case 'co-op':
    case 'no-co-op': {
      const body = { coOp: intent === 'co-op' }
      accepted(visit, await api.PUT('/library/{id}/co-op', { params, body }))
      break
    }
    case 'refresh': {
      const refreshed = await api.POST('/library/{id}/refresh', { params })
      if (refreshed.response.status >= 500) {
        return data({ error: 'Could not refresh the game. Try again in a minute.' }, 502)
      }
      accepted(visit, refreshed)
      break
    }
    default:
      throw new Response(null, { status: 400 })
  }
  const { pathname, search } = new URL(visit.request.url)
  return redirect(pathname + search)
}

export default function GamePage() {
  const { game, from, showCompleted, following, timeZone } = useLoaderData<typeof loader>()
  const failed = useActionData<typeof action>()
  const hrefOf = (completed: boolean, follow: boolean) =>
    address(`/${game.id}`, { from, completed: completed ? '1' : '', follow: follow ? '1' : '' })

  return (
    <AppFrame app={games}>
      <title>{game.name}</title>
      <DetailHeader
        breadcrumb={[originOf(from), { label: game.name }]}
        title={game.name}
        artwork={<GameArt {...game} eager />}
        meta={
          <>
            {[
              `${hours(game.playtime)} played`,
              `Completion: ${formatPercent(game.completion)}`,
              `Last synced: ${showDateTime(game.lastSyncedAt, timeZone)}`
            ].join(' · ')}
            {game.delisted && (
              <Badge variant="warn" className="ml-2">
                Delisted
              </Badge>
            )}
          </>
        }
        favourite={<FavouriteForm {...game} className="text-2xl" />}
        actions={
          <>
            <form method="post" data-keep-place onSubmit={keepPlaceSubmit}>
              <Input type="hidden" name="anchor" value="" readOnly />
              <TogglePill
                type="submit"
                name="intent"
                value={game.coOp ? 'no-co-op' : 'co-op'}
                label="Co-op"
                active={game.coOp}
                className="text-fg"
              />
            </form>
            <form method="post" id="refresh" data-keep-place onSubmit={keepPlaceSubmit}>
              <Input type="hidden" name="anchor" value="" readOnly />
              <Button type="submit" name="intent" value="refresh" variant="secondary">
                Refresh
              </Button>
            </form>
          </>
        }
      />
      {failed && (
        <Alert tone="danger" className="mb-6">
          {failed.error}
        </Alert>
      )}
      <div className="space-y-6">
        <ChoiceLinks
          aria-label="Achievements"
          choices={[
            {
              label: 'Refresh every minute',
              href: hrefOf(showCompleted, !following),
              active: following
            },
            {
              label: 'Show completed',
              href: hrefOf(!showCompleted, following),
              active: showCompleted
            }
          ]}
        />
        {following && (
          <noscript>
            <Alert>Turn on JavaScript to refresh every minute.</Alert>
          </noscript>
        )}
        <Achievements achievements={game.achievements} showCompleted={showCompleted} />
        <TimeZoneNote timeZone={timeZone} />
      </div>
      {following && <FollowRefresh />}
    </AppFrame>
  )
}
