const TOPICS = new Map([
  ['agents', { name: 'Factory and agents', use: 'What the factory and its agents report.' }],
  ['apps', { name: 'Apps', use: 'What the other apps tell. None of them does yet.' }]
])

/** A type of Slack message, as the page shows it. */
export const topicOf = (id: string | null | undefined) => TOPICS.get(id ?? '')
