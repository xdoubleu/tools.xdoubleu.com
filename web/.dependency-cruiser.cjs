const fs = require('node:fs')
const path = require('node:path')

// Folders under app/, components/ and lib/ that serve every domain. lib/oauth2as
// belongs to app/oauth (it mirrors the api's package name).
const SHARED_FOLDERS = ['ui', 'notifications', 'gen', 'oauth2as', 'offline']

// hooks/ is flat, so each hook is assigned here; a hook in no domain is shared.
const DOMAIN_HOOKS = {
  books: [
    'useBooks',
    'useBookSeries',
    'useSeriesList',
    'useKoboGateway',
    'useOfflineBooks',
    'usePhysicalCopy',
    'useReadingState'
  ],
  family: ['useFamily'],
  feeds: [
    'useFeeds',
    'useFeedExpiry',
    'useFeedFilteredItems',
    'useFeedRuleSuggestions',
    'useFeedDropSuggestions',
    'useCuratedFeed'
  ],
  games: ['useGames'],
  learningpaths: ['useLearningPaths', 'useTodoistConnection'],
  mealplans: ['useMealPlans'],
  monitoring: ['useMonitoring'],
  movies: ['useMovies'],
  factory: ['useFactory', 'useBoardActions', 'useBoardFilters'],
  recipes: ['useRecipes'],
  shoppinglist: ['useShoppingList'],
  taste: ['useTaste', 'useTasteShows', 'useTasteBacklog'],
  todos: ['useTodos', 'useTodoShortcuts'],
  trains: ['useTrains', 'useJourneySocket'],
  'user-management': ['useUserManagement']
}
const SHARED_HOOKS = [
  'navigation',
  'useAsyncAction',
  'useDashboardChartState',
  'useAuth',
  'useCopyFeedback',
  'useFormFields',
  'useNow',
  'useIngredientCatalog',
  'useKeyboardInset',
  'useLocalStorage',
  'useNotificationSettings',
  'usePaginatedList',
  'useProgressSocket',
  'useSharedList',
  'useToday',
  'useScrolledTitle',
  'useWakeLock'
]

// The only cross-domain edges, importer → imported. Each follows the api:
// shoppinglist reads mealplans, which reads recipes; learningpaths resolves
// books and feeds; monitoring shows the admin-only unhealthy feeds; books' stats page shows the feeds widget, mirroring the
// api's books reading view; the oauth consent page delegates to agent accounts.
// Shared code (outside any domain) may import every domain.
const ALLOWED_EDGES = {
  books: ['feeds'],
  learningpaths: ['books', 'feeds'],
  mealplans: ['recipes'],
  monitoring: ['feeds'],
  oauth: ['user-management'],
  shoppinglist: ['mealplans', 'recipes']
}
const UNRESTRICTED_IMPORTERS = []

const subfolders = (dir) =>
  fs
    .readdirSync(path.join(__dirname, dir), { withFileTypes: true })
    .filter((entry) => entry.isDirectory() && !SHARED_FOLDERS.includes(entry.name))
    .map((entry) => entry.name)

// Domains that have moved to apps/<domain>/web.
const movedApps = fs
  .readdirSync(path.join(__dirname, '../apps'))
  .filter((app) => fs.existsSync(path.join(__dirname, '../apps', app, 'web')))

const domains = [
  ...new Set([
    ...subfolders('app'),
    ...subfolders('components'),
    ...subfolders('lib'),
    ...movedApps
  ])
]

const classified = new Set([...Object.values(DOMAIN_HOOKS).flat(), ...SHARED_HOOKS])
const unclassified = fs
  .readdirSync(path.join(__dirname, 'hooks'))
  .map((file) => file.replace(/\.tsx?$/, ''))
  .filter((hook) => !classified.has(hook))
if (unclassified.length > 0) {
  throw new Error(
    `.dependency-cruiser.cjs: add ${unclassified.join(', ')} to DOMAIN_HOOKS or SHARED_HOOKS`
  )
}

const domainPath = (domain) => {
  const hooks = DOMAIN_HOOKS[domain] ?? []
  const folders = `^(?:app|components|lib)/${domain}/|^\\.\\./apps/${domain}/web/`
  return hooks.length > 0 ? `${folders}|^hooks/(?:${hooks.join('|')})\\.tsx?$` : folders
}

module.exports = {
  forbidden: domains.map((domain) => ({
    name: `no-cross-domain-imports:${domain}`,
    comment: `Only ${domain} and its allowed importers may import ${domain}'s app/, components/, lib/ or hooks/ files.`,
    severity: 'error',
    from: {
      path: domains
        .filter(
          (importer) =>
            importer !== domain &&
            !UNRESTRICTED_IMPORTERS.includes(importer) &&
            !(ALLOWED_EDGES[importer] ?? []).includes(domain)
        )
        .map(domainPath)
    },
    to: { path: domainPath(domain) }
  })),
  options: {
    doNotFollow: {
      path: 'node_modules'
    },
    tsPreCompilationDeps: true,
    tsConfig: {
      fileName: 'tsconfig.json'
    },
    enhancedResolveOptions: {
      exportsFields: ['exports'],
      conditionNames: ['import', 'require', 'node', 'default']
    }
  }
}
