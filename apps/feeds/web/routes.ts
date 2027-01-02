import { appRoute } from '../../../common/web/server/lib/routeConfig'

export default [
  appRoute('feeds', '/', 'stream.tsx'),
  appRoute('feeds', '/saved', 'saved.tsx'),
  appRoute('feeds', '/hidden', 'hidden.tsx'),
  appRoute('feeds', '/manage', 'manage.tsx'),
  appRoute('feeds', '/add', 'add.tsx'),
  appRoute('feeds', '/settings', 'settings.tsx'),
  appRoute('feeds', '/:id', 'article.tsx'),
  appRoute('feeds', '/email/inbound', 'newsletters.ts')
]
