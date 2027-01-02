import { appRoute } from '../../../common/web/server/lib/routeConfig'

export default [
  appRoute('todos', '/', 'inbox.tsx'),
  appRoute('todos', '/today', 'today.tsx'),
  appRoute('todos', '/upcoming', 'upcoming.tsx'),
  appRoute('todos', '/project/:id', 'project.tsx'),
  appRoute('todos', '/project/:id/settings', 'project-settings.tsx'),
  appRoute('todos', '/label/:id', 'label.tsx'),
  appRoute('todos', '/lists', 'lists.tsx'),
  appRoute('todos', '/new', 'new-task.tsx'),
  appRoute('todos', '/quick-add/preview', 'quick-add-preview.ts'),
  appRoute('todos', '/task/:id', 'task.tsx'),
  appRoute('todos', '/help', 'help.tsx'),
  appRoute('todos', '/hooks/connect', 'hooks-connect.ts'),
  appRoute('todos', '/hooks/callback', 'hooks-callback.tsx'),
  appRoute('todos', '/webhooks/:id', 'webhooks.ts')
]
