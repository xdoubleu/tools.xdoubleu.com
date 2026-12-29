// SWR cache keys. Readers and mutate() calls must both use these: SWR
// serializes keys, so drift silently breaks revalidation.

const tasteRecommendations = '/taste/recommendations'

export const swrKeys = {
  currentUser: '/auth/current-user',
  passkeys: '/auth/passkeys',
  pocketIdLink: '/auth/pocket-id',
  userManagementUsers: '/user-management/users',
  userManagementAgents: '/user-management/agents',
  monitoringOAuthConnections: '/monitoring/oauth-connections',
  family: '/family',
  today: '/home/today',
  // Not under /api: kamal-proxy routes that to the Go service.
  webRelease: '/release',

  learningPaths: '/learningpaths',
  learningPath: (id: string) => `/learningpaths/${id}`,
  todoistConnection: '/learningpaths/todoist-connection',

  factoryTasks: '/factory/tasks',
  factoryRepos: '/factory/repos',
  factoryRunners: '/factory/runners',
  factoryRoutines: '/factory/routines',
  factoryMonitoring: '/factory/monitoring',
  factoryTask: (id: string) => ['/factory/task', id] as const,
  factoryJobEvents: (jobId: string) => ['/factory/job-events', jobId] as const,

  tasteBacklog: (shared = false) => `/taste/backlog${shared ? '/shared' : ''}`,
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
    (shared ? ['/taste/events', domain, 'shared'] : ['/taste/events', domain]) as readonly unknown[]
} as const
