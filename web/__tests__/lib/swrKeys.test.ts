import { isGamesLibraryKey, swrKeys } from '@/lib/swrKeys'

// Pins every key to its exact literal: SWR serializes keys, so drift splits
// the cache between readers and invalidators.
describe('swrKeys', () => {
  it('static keys match their historical literals', () => {
    expect(swrKeys.currentUser).toBe('/auth/current-user')
    expect(swrKeys.userManagementUsers).toBe('/user-management/users')
    expect(swrKeys.webRelease).toBe('/release')
    expect(swrKeys.books).toBe('/books')
    expect(swrKeys.koboDevices).toBe('/books/kobo/devices')
    expect(swrKeys.bookDuplicates).toBe('/books/duplicates')
    expect(swrKeys.resyncProposals).toBe('/books/resync-proposals')
    expect(swrKeys.games).toBe('/games')
    expect(swrKeys.polls).toBe('/polls')
    expect(swrKeys.gamesRecent).toBe('/games/recent')
    expect(swrKeys.gamesIntegrations).toBe('/games/integrations')
    expect(swrKeys.mealPlans).toBe('/mealplans')
    expect(swrKeys.recipes).toBe('/recipes')
    expect(swrKeys.stores).toBe('/shoppinglist/stores')
    expect(swrKeys.itemNames).toBe('/shoppinglist/item-names')
    expect(swrKeys.itemCategories).toBe('/shoppinglist/item-categories')
    expect(swrKeys.planIngredientGroupsAll).toBe('/shoppinglist/groups/all')
  })

  it('dynamic keys match their historical shapes', () => {
    expect(swrKeys.booksProgress('a', 'b')).toEqual(['/books/progress', 'a', 'b'])
    expect(swrKeys.kepubStatus('42')).toEqual(['/books/kepub-status', '42'])
    expect(swrKeys.game(7)).toBe('/games/7')
    expect(swrKeys.poll('p1')).toBe('/polls/p1')
    expect(swrKeys.sharedPoll('t')).toEqual(['/polls/shared', 't'])
    expect(swrKeys.gamesDistribution(3)).toBe('/games/distribution/3')
    expect(swrKeys.gamesDistribution(3, 'all')).toBe('/games/distribution/3')
    expect(swrKeys.gamesDistribution(3, 'co-op')).toEqual(['/games/distribution', 3, 'co-op'])
    expect(swrKeys.gamesByMode('solo')).toEqual(['/games', 'solo'])
    expect(swrKeys.gamesProgress('a', 'b')).toEqual(['/games/progress', 'a', 'b'])
    expect(swrKeys.mealPlan('p1', 2)).toBe('/mealplans/p1?offset=2')
    expect(swrKeys.mealSuggestions('p1', '2026-07-04', 'dinner')).toBe(
      '/mealplans/p1/suggest?d=2026-07-04&s=dinner'
    )
    expect(swrKeys.recipe('r1')).toBe('/recipes/r1')
    expect(swrKeys.recipe('r1', 4)).toBe('/recipes/r1?servings=4')
    expect(swrKeys.shoppingList('u1')).toBe('/shoppinglist?owner=u1')
    expect(swrKeys.shoppingListExport('p1', ['b', 'a'])).toBe(
      '/shoppinglist/export/p1?excluded=a,b'
    )
    expect(swrKeys.shoppingListExportAll(['b', 'a'])).toBe('/shoppinglist/export/all?excluded=a,b')
    expect(swrKeys.planIngredientGroups('p1')).toBe('/shoppinglist/groups/p1')
    expect(swrKeys.shoppingCategories('u1')).toBe('/shoppinglist/categories?owner=u1')
    expect(swrKeys.storeCategories('s1')).toBe('/shoppinglist/stores/s1/categories')
  })

  it('does not mutate the excludedGroups argument', () => {
    const groups = ['b', 'a']
    swrKeys.shoppingListExport('p1', groups)
    expect(groups).toEqual(['b', 'a'])
  })

  it('webRelease stays off /api, which the DO ingress routes to the api service', () => {
    expect(swrKeys.webRelease.startsWith('/api')).toBe(false)
  })
})

// isGamesLibraryKey drives one mutate filter across every mode and the
// distribution, so a co-op toggle or refresh refreshes all of them.
describe('isGamesLibraryKey', () => {
  it('matches the overview and distribution keys in every mode', () => {
    expect(isGamesLibraryKey('/games')).toBe(true)
    expect(isGamesLibraryKey(['/games', 'co-op'])).toBe(true)
    expect(isGamesLibraryKey('/games/distribution/3')).toBe(true)
    expect(isGamesLibraryKey(['/games/distribution', 3, 'solo'])).toBe(true)
  })

  it('ignores other games keys', () => {
    expect(isGamesLibraryKey('/games/42')).toBe(false)
    expect(isGamesLibraryKey('/games/recent')).toBe(false)
    expect(isGamesLibraryKey(42)).toBe(false)
    expect(isGamesLibraryKey({})).toBe(false)
    expect(isGamesLibraryKey(['/books', 'x'])).toBe(false)
  })
})
