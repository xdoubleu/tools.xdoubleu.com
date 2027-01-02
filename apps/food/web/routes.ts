import { appRoute } from '../../../common/web/server/lib/routeConfig'

export default [
  appRoute('food', '/', 'plan.tsx'),
  appRoute('food', '/plan/add', 'add-meal.tsx'),
  appRoute('food', '/plan/meals/:id', 'meal.tsx'),
  appRoute('food', '/recipes', 'recipes.tsx'),
  appRoute('food', '/recipes/new', 'new-recipe.tsx'),
  appRoute('food', '/recipes/:id', 'recipe.tsx'),
  appRoute('food', '/recipes/:id/edit', 'edit-recipe.tsx'),
  appRoute('food', '/shoppinglist', 'shopping.tsx'),
  appRoute('food', '/shoppinglist/export', 'export.tsx'),
  appRoute('food', '/shoppinglist/export.txt', 'export-text.ts'),
  appRoute('food', '/shoppinglist/settings', 'settings.tsx'),
  appRoute('food', '/recipes/list', 'old-address.ts'),
  appRoute('food', '/mealplans', 'old-address.ts'),
  appRoute('food', '/mealplans/:id', 'old-address.ts'),
  appRoute('food', '/calendar/connect', 'calendar-connect.ts'),
  appRoute('food', '/calendar/callback', 'calendar-callback.tsx'),
  appRoute('food', '/mealplans/ical/:file', 'calendar.ts')
]
