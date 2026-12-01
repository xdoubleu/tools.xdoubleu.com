// SWR cache keys. Readers and mutate() calls must both use these: SWR
// serializes keys, so drift silently breaks revalidation.

const tasteRecommendations = '/taste/recommendations'

// The library overview and distribution keys, across every play mode, so one
// mutate filter refreshes them all (the bare '/games' key is unfiltered).
export const isGamesLibraryKey = (key: unknown): boolean =>
  typeof key === 'string'
    ? key === '/games' || key.startsWith('/games/distribution')
    : Array.isArray(key) && (key[0] === '/games' || key[0] === '/games/distribution')

export const swrKeys = {
  currentUser: '/auth/current-user',
  passkeys: '/auth/passkeys',
  userManagementUsers: '/user-management/users',
  userManagementAgents: '/user-management/agents',
  monitoringOAuthConnections: '/monitoring/oauth-connections',
  monitoringNotificationSettings: '/monitoring/notification-settings',
  family: '/family',
  today: '/dashboard/today',
  // Not under /api: kamal-proxy routes that to the Go service.
  webRelease: '/release',

  trainsStations: (query: string) => ['/trains/stations', query] as const,
  trainsJourneys: (
    originStopId: string,
    destinationStopId: string,
    time: string,
    arriveBy: boolean
  ) => ['/trains/journeys', originStopId, destinationStopId, time, arriveBy] as const,
  trainsJourneyDetail: (journeyId: string) => ['/trains/journey', journeyId] as const,
  trainsSavedCommutes: '/trains/saved-commutes',

  dashboardShare: (kind: 'games' | 'reading') => `/dashboard/share/${kind}`,
  dashboardReading: (token: string) => `/dashboard/reading/${token}`,
  dashboardReadingProgress: (token: string, dateStart?: string, dateEnd?: string) =>
    ['/dashboard/reading-progress', token, dateStart, dateEnd] as const,
  dashboardReadingSeries: (token: string) => `/dashboard/reading/${token}/series`,
  dashboardFeedsSummary: (token: string) => `/dashboard/reading/${token}/feeds-summary`,
  dashboardGames: (token: string) => `/dashboard/games/${token}`,
  dashboardGamesProgress: (token: string, dateStart?: string, dateEnd?: string) =>
    ['/dashboard/games-progress', token, dateStart, dateEnd] as const,
  dashboardGame: (token: string, gameId: number) => `/dashboard/games/${token}/${gameId}`,
  dashboardRecentGames: (token: string) => `/dashboard/games/${token}/recent`,

  books: '/books',
  booksProgress: (dateStart?: string, dateEnd?: string) =>
    ['/books/progress', dateStart, dateEnd] as const,
  koboDevices: '/books/kobo/devices',
  // Local-only key for polling the kobo-gateway's /status.
  gatewayStatus: '/books/kobo/gateway-status',
  koboDeviceLogs: (id: string) => ['/books/kobo/logs', id] as const,
  bookDuplicates: '/books/duplicates',
  resyncProposals: '/books/resync-proposals',
  bookSources: (bookId: string, overrideTitle = '', overrideAuthor = '') =>
    ['/books/sources', bookId, overrideTitle, overrideAuthor] as const,
  bookSourceStats: '/books/source-stats',
  bookBooksInExactSources: (sources: string[]) =>
    ['/books/exact-sources', [...sources].sort().join(',')] as const,
  kepubStatus: (bookId: string) => ['/books/kepub-status', bookId] as const,
  bookContent: (bookId: string) => ['/books/content', bookId] as const,
  readingState: (bookId: string) => ['/books/reading-state', bookId] as const,
  physicalCopy: (bookId: string) => ['/books/physical-copy', bookId] as const,
  externalBook: (provider: string, providerId: string) =>
    ['/books/external', provider, providerId] as const,
  bookSeriesList: '/books/series-list',
  bookSeries: (name: string) => ['/books/series', name] as const,

  games: '/games',
  gamesByMode: (mode: string) => ['/games', mode] as const,
  game: (gameId: number) => `/games/${gameId}`,
  gamesDistribution: (bucket: number, mode = 'all') =>
    mode === 'all'
      ? `/games/distribution/${bucket}`
      : (['/games/distribution', bucket, mode] as const),
  gamesProgress: (dateStart?: string, dateEnd?: string) =>
    ['/games/progress', dateStart, dateEnd] as const,
  gamesRecent: '/games/recent',
  gamesWishlist: '/games/wishlist',
  gamesIntegrations: '/games/integrations',

  feeds: '/feeds',
  feedItems: (unreadOnly: boolean, feedId?: string, bookmarkedOnly?: boolean) =>
    `/feeds/items?unread=${unreadOnly}&feed=${feedId ?? ''}&bookmarked=${bookmarkedOnly ?? false}`,
  // Under '/feeds/items' so mutateFeedItems' prefix sweep refreshes it too.
  feedFilteredItems: (feedId?: string) => `/feeds/items/filtered?feed=${feedId ?? ''}`,
  feedExpiredItems: (feedId?: string) => `/feeds/items/expired?feed=${feedId ?? ''}`,
  feedLastChanceItems: '/feeds/items/last-chance',
  feedTopItems: '/feeds/items/top',
  // Singular so mutateFeedItems' '/feeds/items' prefix sweep keeps bodies.
  feedItem: (id: string) => `/feeds/item/${id}`,
  feedStats: '/feeds/stats',
  feedFilterRules: '/feeds/filter-rules',
  feedFilterRuleSuggestions: '/feeds/filter-rule-suggestions',
  // Owner's reading-dashboard feeds widget.
  feedsSummary: '/feeds/summary',
  unhealthyFeeds: '/feeds/unhealthy',

  mealPlans: '/mealplans',
  mealPlan: (id: string, offset: number) => `/mealplans/${id}?offset=${offset}`,
  mealSuggestions: (planId: string, mealDate: string, mealSlot: string) =>
    `/mealplans/${planId}/suggest?d=${mealDate}&s=${mealSlot}`,

  recipes: '/recipes',
  allRecipes: '/recipes?all',
  recipe: (id: string, servings?: number) =>
    servings ? `/recipes/${id}?servings=${servings}` : `/recipes/${id}`,

  learningPaths: '/learningpaths',
  learningPath: (id: string) => `/learningpaths/${id}`,
  todoistConnection: '/learningpaths/todoist-connection',

  moviesBacklog: (
    status: string,
    mediaType: string,
    sort: string,
    onMyServices: boolean,
    shared = false
  ) =>
    (shared
      ? ['/movies/backlog', status, mediaType, sort, onMyServices, 'shared']
      : ['/movies/backlog', status, mediaType, sort, onMyServices]) as readonly unknown[],
  moviesSettings: '/movies/settings',
  moviesProviders: '/movies/providers',
  moviesSearch: (query: string, shared = false) =>
    (shared
      ? ['/movies/search', query, 'shared']
      : ['/movies/search', query]) as readonly unknown[],
  moviesTitle: (id: string, shared = false) => `/movies/title/${id}${shared ? '/shared' : ''}`,
  moviesStats: (shared = false) => `/movies/stats${shared ? '/shared' : ''}`,

  todosTasks: (view: string, projectId: string, labelId: string, today: string) =>
    ['/todos/tasks', view, projectId, labelId, today] as const,
  todosProjects: '/todos/projects',
  todosLabels: '/todos/labels',
  todosParse: (text: string, today: string) => ['/todos/parse', text, today] as const,

  polls: '/polls',
  poll: (id: string) => `/polls/${id}`,
  sharedPoll: (token: string) => ['/polls/shared', token] as const,

  factoryTasks: '/factory/tasks',
  factoryRepos: '/factory/repos',
  factoryRunners: '/factory/runners',
  factoryRoutines: '/factory/routines',
  factoryChats: '/factory/chats',
  factoryRunnerRelease: '/downloads/factory-runner-release.txt',
  factoryTask: (id: string) => ['/factory/task', id] as const,
  factoryJobEvents: (jobId: string) => ['/factory/job-events', jobId] as const,

  tasteShows: '/taste/shows',
  tasteShowSearch: (query: string) => ['/taste/shows/search', query] as const,
  tasteStats: (shared = false) => `/taste/stats${shared ? '/shared' : ''}`,
  tasteProfile: (shared = false) => `/taste/profile${shared ? '/shared' : ''}`,
  tasteRecommendationsPrefix: tasteRecommendations,
  tasteRecommendations: (domain: string, track: string, shared = false) =>
    (shared
      ? [tasteRecommendations, domain, track, 'shared']
      : [tasteRecommendations, domain, track]) as readonly unknown[],
  tasteEvents: (domain: string, shared = false) =>
    (shared
      ? ['/taste/events', domain, 'shared']
      : ['/taste/events', domain]) as readonly unknown[],

  shoppingList: (ownerUserId: string) => `/shoppinglist?owner=${ownerUserId}`,
  shoppingListExport: (planId: string, excludedGroups: readonly string[]) =>
    `/shoppinglist/export/${planId}?excluded=${[...excludedGroups].sort().join(',')}`,
  shoppingListExportAll: (excludedGroups: readonly string[]) =>
    `/shoppinglist/export/all?excluded=${[...excludedGroups].sort().join(',')}`,
  planIngredientGroups: (planId: string) => `/shoppinglist/groups/${planId}`,
  planIngredientGroupsAll: '/shoppinglist/groups/all',
  shoppingCategories: (ownerUserId: string) => `/shoppinglist/categories?owner=${ownerUserId}`,
  stores: '/shoppinglist/stores',
  storeCategories: (storeId: string) => `/shoppinglist/stores/${storeId}/categories`,
  itemNames: '/shoppinglist/item-names',
  itemCategories: '/shoppinglist/item-categories',
  ingredientUnits: '/shoppinglist/ingredient-units'
} as const
