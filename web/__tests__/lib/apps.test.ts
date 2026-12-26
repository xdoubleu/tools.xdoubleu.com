import {
  APPS,
  appForPath,
  artworkApp,
  defaultPins,
  pinnableApps,
  resolvePins,
  visibleApps,
  visibleSections
} from '@/lib/apps'

type IdsApp = { id: string }

const ids = (apps: IdsApp[]) => apps.map((a) => a.id)

describe('visibleApps', () => {
  it('shows every app to an admin who is in every group', () => {
    const appAccess = APPS.map((a) => a.grant ?? a.id)
    expect(visibleApps({ role: 'admin', appAccess })).toEqual(APPS)
  })

  it('opens no app for being an admin', () => {
    const result = ids(visibleApps({ role: 'admin' }))
    expect(result).toEqual(['settings', 'family', 'user-management'])
  })

  it('shows the connections only to who manages the factory', () => {
    const factory = ids(visibleApps({ role: 'user', appAccess: ['factory'] }))
    expect(factory).toEqual(['settings', 'family', 'factory'])
    const admin = ids(visibleApps({ role: 'user', appAccess: ['factory', 'factory_admin'] }))
    expect(admin).toEqual(['settings', 'family', 'factory', 'monitoring'])
  })

  it('shows a regular user only granted and always-visible apps', () => {
    const result = ids(visibleApps({ role: 'user', appAccess: ['books', 'feeds'] }))
    expect(result).toEqual(['feeds', 'books', 'settings', 'family'])
  })

  it('hides admin-only apps from users and treats missing grants as none', () => {
    const result = ids(visibleApps({ role: 'user' }))
    expect(result).toEqual(['settings', 'family'])
  })
})

describe('visibleSections', () => {
  it('groups in order and drops empty groups', () => {
    const sections = visibleSections({ role: 'user', appAccess: ['trains'] })
    expect(sections.map((s) => s.title)).toEqual(['Transit', 'Account'])
  })
})

describe('artworkApp', () => {
  it('finds apps with their own artwork only', () => {
    expect(artworkApp('recipes')?.id).toBe('recipes')
    expect(artworkApp('movies')).toBeUndefined()
    expect(artworkApp('')).toBeUndefined()
  })
})

describe('registry', () => {
  it('flags the apps with artwork and none as external', () => {
    expect(ids(APPS.filter((a) => artworkApp(a.id)))).toEqual([
      'feeds',
      'books',
      'games',
      'todos',
      'recipes',
      'mealplans',
      'shoppinglist'
    ])
    expect(ids(APPS.filter((a) => a.external))).toEqual([])
  })

  it('has unique ids and an icon on every app', () => {
    expect(new Set(ids(APPS)).size).toBe(APPS.length)
    expect(APPS.every((a) => a.icon)).toBe(true)
  })
})

describe('sections', () => {
  it("lists each app's pages", () => {
    const sections = Object.fromEntries(
      APPS.filter((a) => a.sections).map((a) => [a.id, a.sections])
    )
    expect(sections).toEqual({
      books: [
        { label: 'Stats', href: '/books/stats' },
        { label: 'Library', href: '/books/library' }
      ],
      games: [
        { label: 'Stats', href: '/games/stats' },
        { label: 'Library', href: '/games/library' }
      ],
      factory: [
        { label: 'Board', href: '/factory' },
        { label: 'Monitoring', href: '/factory/monitoring' },
        {
          label: 'Config',
          href: '/factory/runners',
          also: ['/factory/routines', '/factory/repos']
        }
      ],
      monitoring: [{ label: 'Connections', href: '/monitoring/connections' }],
      movies: [
        { label: 'Backlog', href: '/movies' },
        { label: 'Stats', href: '/movies/stats' }
      ],
      taste: [
        { label: 'Picks', href: '/taste' },
        { label: 'Profile', href: '/taste/profile' },
        { label: 'Stats', href: '/taste/stats' },
        { label: 'Shows', href: '/taste/shows' },
        { label: 'History', href: '/taste/history' },
        { label: 'Backlog', href: '/taste/backlog' }
      ],
      todos: [
        { label: 'Inbox', href: '/todos' },
        { label: 'Today', href: '/todos/today' },
        { label: 'Upcoming', href: '/todos/upcoming' },
        { label: 'Lists', href: '/todos/lists' }
      ]
    })
  })
})

describe('appForPath', () => {
  it.each([
    ['/feeds', 'feeds'],
    ['/recipes/list', 'recipes'],
    ['/recipes/abc-123', 'recipes'],
    ['/books/stats', 'books'],
    ['/books/library', 'books'],
    ['/games/123', 'games'],
    ['/games/stats', 'games'],
    ['/monitoring/connections', 'monitoring'],
    ['/monitoring/issues', 'monitoring'],
    ['/settings', 'settings']
  ])('maps %s to %s', (path, id) => {
    expect(appForPath(path)?.id).toBe(id)
  })

  it('does not match a longer sibling segment or the home page', () => {
    expect(appForPath('/feedsfoo')).toBeUndefined()
    expect(appForPath('/')).toBeUndefined()
    expect(appForPath('/dashboard')).toBeUndefined()
  })
})

describe('defaultPins', () => {
  it('prefers books, feeds and meal plans, in that order', () => {
    const user = { role: 'user', appAccess: ['food', 'trains', 'feeds', 'books'] }
    expect(ids(defaultPins(user))).toEqual(['books', 'feeds', 'mealplans'])
  })

  it('uses only the fixed favourites the user can open', () => {
    expect(
      ids(defaultPins({ role: 'user', appAccess: ['books', 'trains', 'movies', 'taste'] }))
    ).toEqual(['books'])
    expect(ids(defaultPins({ role: 'user', appAccess: [] }))).toEqual([])
  })

  it('gives an admin only the favourites they can open', () => {
    expect(ids(defaultPins({ role: 'admin', appAccess: ['feeds'] }))).toEqual(['feeds'])
  })
})

describe('resolvePins', () => {
  const books = { role: 'user', appAccess: ['books', 'feeds', 'food', 'trains'] }

  it('uses the default pins until the user chooses', () => {
    expect(ids(resolvePins({ ...books, tabPins: ['trains'] }))).toEqual([
      'books',
      'feeds',
      'mealplans'
    ])
  })

  it('keeps a saved choice in its order', () => {
    const user = { ...books, tabPins: ['trains', 'books'], tabPinsCustomised: true }
    expect(ids(resolvePins(user))).toEqual(['trains', 'books'])
  })

  it('treats a chosen but missing list as none', () => {
    expect(ids(resolvePins({ ...books, tabPinsCustomised: true }))).toEqual([])
  })

  it('honours a deliberate empty choice', () => {
    expect(ids(resolvePins({ ...books, tabPins: [], tabPinsCustomised: true }))).toEqual([])
  })

  it('drops a pin the user lost access to without filling the gap', () => {
    const user = {
      role: 'user',
      appAccess: ['books', 'feeds'],
      tabPins: ['movies', 'books'],
      tabPinsCustomised: true
    }
    expect(ids(resolvePins(user))).toEqual(['books'])
  })

  it('ignores duplicates and unknown ids', () => {
    const user = { ...books, tabPins: ['books', 'books', 'ghost'], tabPinsCustomised: true }
    expect(ids(resolvePins(user))).toEqual(['books'])
  })

  it('never pins the account entries', () => {
    const user = { ...books, tabPins: ['settings'], tabPinsCustomised: true }
    expect(ids(resolvePins(user))).toEqual([])
  })

  it('lets an admin pin an admin app', () => {
    const user = {
      role: 'admin',
      tabPins: ['user-management'],
      tabPinsCustomised: true
    }
    expect(ids(resolvePins(user))).toEqual(['user-management'])
  })
})

describe('pinnableApps', () => {
  it('leaves out the account entries', () => {
    expect(ids(pinnableApps({ role: 'user', appAccess: ['books'] }))).toEqual(['books'])
  })
})
