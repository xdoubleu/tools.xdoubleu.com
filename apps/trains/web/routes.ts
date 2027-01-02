import { appRoute } from '../../../common/web/server/lib/routeConfig'

export default [
  appRoute('trains', '/', 'plan.tsx'),
  appRoute('trains', '/:journeyId', 'journey.tsx')
]
