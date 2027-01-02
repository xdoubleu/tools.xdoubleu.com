import { appRoute } from '../../../common/web/server/lib/routeConfig'

export default [
  appRoute('polls', '/', 'polls.tsx'),
  appRoute('polls', '/new', 'new-poll.tsx'),
  appRoute('polls', '/:id', 'poll.tsx'),
  appRoute('polls', '/vote/:token', 'shared-poll.tsx'),
  appRoute('polls', '/polls/vote/:token', 'old-vote.ts')
]
