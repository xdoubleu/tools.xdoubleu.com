import icon from './icon.svg?url'
import type { FramedApp } from '@platform/components/AppFrame'
import './theme.css'

export const food: FramedApp = {
  id: 'food',
  name: 'Food',
  icon,
  pages: [
    { href: '/', label: 'Meal plan' },
    { href: '/recipes', label: 'Recipes' },
    { href: '/shoppinglist', label: 'Shopping list' }
  ],
  // The top of the shopping list, so that is one tap away on a phone too.
  action: { href: '/shoppinglist?add', label: 'Add item' },
  push: true
}
