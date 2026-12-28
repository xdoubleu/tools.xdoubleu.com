type Site = {
  name: string
  /** The platform's own, for admins, or everybody's own. */
  owner: 'platform' | 'personal'
  /** What it is used for. */
  use: string
  /** Where someone signs in: the browser only lets a form lead to a listed address. */
  signIn: string
  /** Where to end the connection at the service itself, if it can't be done from here. */
  manage: string
}

const SITES = new Map<string, Site>([
  [
    'github',
    {
      name: 'GitHub',
      owner: 'platform',
      use: 'The factory uses it for the repository.',
      signIn: 'https://github.com',
      manage: 'https://github.com/settings/applications'
    }
  ],
  [
    'sentry',
    {
      name: 'Sentry',
      owner: 'platform',
      use: 'The factory reads errors with it.',
      signIn: 'https://sentry.io',
      manage: 'https://sentry.io/settings/account/authorizations/'
    }
  ],
  [
    'steam',
    {
      name: 'Steam',
      owner: 'personal',
      use: 'Games finds your library with it. It only learns which account is yours.',
      signIn: 'https://steamcommunity.com',
      manage: 'https://steamcommunity.com'
    }
  ],
  [
    'todoist',
    {
      name: 'Todoist',
      owner: 'personal',
      use: 'Learning paths adds your reminders with it.',
      signIn: 'https://app.todoist.com',
      manage: 'https://app.todoist.com/app/settings/integrations'
    }
  ]
])

export const siteOf = (id: string | null | undefined) => SITES.get(id ?? '')

/** Every address where someone signs in. */
export const signInAddresses = [...SITES.values()].map((site) => site.signIn).join(' ')
