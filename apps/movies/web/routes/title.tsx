import { useLoaderData, type ActionFunctionArgs, type LoaderFunctionArgs } from 'react-router'
import { AppFrame } from '@platform/components/AppFrame'
import { TimeZoneNote } from '@platform/components/TimeZoneNote'
import { answered } from '@platform/lib/api.server'
import { visitorTimeZone } from '@platform/lib/timeZone.server'
import { todayIn } from '@platform/lib/today'
import { Artwork } from '@/components/ui/artwork'
import { Badge } from '@/components/ui/badge'
import { DetailHeader } from '@/components/ui/detail-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { pluralize } from '@/lib/format'
import { listHref } from '@/lib/listScope'
import { moviesOn } from '../app'
import { Offers } from '../components/Offers'
import { RatingForm } from '../components/RatingForm'
import { SeasonList } from '../components/SeasonList'
import { StatusForm } from '../components/StatusForm'
import { TitleForms } from '../components/TitleForms'
import TmdbAttribution from '../components/TmdbAttribution'
import { WatchList } from '../components/WatchList'
import { isShared, listQuery, moviesApi } from '../lib/api.server'
import { mediaTypeLabel, posterUrl, releaseLabel } from '../lib/format'
import { changeTitle } from '../lib/title.server'

type Asked = { id?: string }

const idOf = ({ id = '' }: Asked) => id

export async function loader(visit: LoaderFunctionArgs) {
  const shared = isShared(visit)
  const params = { path: { id: idOf(visit.params) }, query: listQuery(shared) }
  const title = answered(visit, await moviesApi(visit).GET('/movies/titles/{id}', { params }))
  const timeZone = visitorTimeZone(visit.request)
  return {
    title,
    shared,
    copied: new URL(visit.request.url).searchParams.has('copied'),
    timeZone,
    today: todayIn(timeZone)
  }
}

export const action = (visit: ActionFunctionArgs) => changeTitle(visit, idOf(visit.params))

export default function TitlePage() {
  const { title, shared, copied, timeZone, today } = useLoaderData<typeof loader>()
  const { originalTitle, rating } = title
  const facts = [
    mediaTypeLabel(title.type),
    releaseLabel(title.releaseDate ?? '', today),
    title.runtime && `${title.runtime} min`,
    title.seasonCount && pluralize(title.seasonCount, 'season')
  ]
  return (
    <AppFrame app={moviesOn(shared)}>
      <title>{title.title}</title>
      <DetailHeader
        breadcrumb={[
          { label: 'Movies & series', href: listHref('/', shared) },
          { label: title.title }
        ]}
        title={title.title}
        subtitle={originalTitle === title.title ? undefined : originalTitle}
        artwork={
          <Artwork src={posterUrl(title.posterPath, 'w342')} title={title.title} size="lg" />
        }
        meta={facts.filter(Boolean).join(' · ')}
        status={<StatusForm title={title} />}
      />
      <div className="min-w-0 space-y-6">
        {title.genres.length > 0 && (
          <div className="flex flex-wrap gap-2">
            {title.genres.map((genre) => (
              <Badge key={genre} variant="secondary">
                {genre}
              </Badge>
            ))}
          </div>
        )}
        {title.overview && <p className="text-sm">{title.overview}</p>}
        {(title.status === 'watched' || rating !== undefined) && (
          <RatingForm rating={rating ?? 0} />
        )}
        {title.type === 'series' ? (
          <SeasonList title={title} timeZone={timeZone} />
        ) : (
          <section id="watches" className="scroll-mt-4 space-y-2">
            <SectionHeading level="eyebrow" as="h2">
              Watched
            </SectionHeading>
            <WatchList anchor="watches" watches={title.watches} timeZone={timeZone} />
          </section>
        )}
        <Offers offers={title.offers} watchLink={title.watchLink} />
        <TitleForms title={title} shared={shared} copied={copied} />
        <TimeZoneNote timeZone={timeZone} />
      </div>
      <TmdbAttribution />
      <script src="/keep-place.js" />
    </AppFrame>
  )
}
