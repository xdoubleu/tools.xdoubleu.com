import type { RouteConfigEntry } from '@react-router/dev/routes'
import alerts from '../../../../apps/alerts/web/routes'
import books from '../../../../apps/books/web/routes'
import connections from '../../../../apps/connections/web/routes'
import family from '../../../../apps/family/web/routes'
import feeds from '../../../../apps/feeds/web/routes'
import food from '../../../../apps/food/web/routes'
import games from '../../../../apps/games/web/routes'
import learningpaths from '../../../../apps/learningpaths/web/routes'
import movies from '../../../../apps/movies/web/routes'
import polls from '../../../../apps/polls/web/routes'
import taste from '../../../../apps/taste/web/routes'
import todos from '../../../../apps/todos/web/routes'
import trains from '../../../../apps/trains/web/routes'

/** Each app owns its route config; the page server builds one app at a time. */
export const appRoutes: Record<string, RouteConfigEntry[]> = {
  alerts,
  books,
  connections,
  family,
  feeds,
  food,
  games,
  learningpaths,
  movies,
  polls,
  taste,
  todos,
  trains
}

export const appIds = Object.keys(appRoutes)
