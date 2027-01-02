import { appRoute } from '../../../common/web/server/lib/routeConfig'

export default [
  appRoute('learningpaths', '/', 'paths.tsx'),
  appRoute('learningpaths', '/new', 'new-path.tsx'),
  appRoute('learningpaths', '/list', 'old-address.ts'),
  appRoute('learningpaths', '/settings', 'old-address.ts'),
  appRoute('learningpaths', '/:id', 'path.tsx'),
  appRoute('learningpaths', '/:id/edit', 'edit-path.tsx'),
  appRoute('learningpaths', '/:id/quiz/:moduleId', 'quiz.tsx')
]
