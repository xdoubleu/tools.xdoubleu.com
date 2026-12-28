import { Alert } from '@/components/ui/alert'
import { SettingsSection } from '@/components/ui/settings-section'
import { EmptyState } from '@/components/ui/states'
import type { Slack } from '../lib/api.server'
import { TopicRow } from './TopicRow'

type SlackSectionProps = { slack: Slack; result: string | null }

/** Which type of message goes to which Slack channel. */
export function SlackSection({ slack: { setUp, topics, channels }, result }: SlackSectionProps) {
  return (
    <SettingsSection
      title="Slack"
      description="Where messages go. Saving sends a test message first. Urgent alerts are not here: the monitoring sends those itself."
    >
      {result === 'saved' && <Alert tone="success">The test message arrived.</Alert>}
      {result === 'failed' && (
        <Alert tone="danger">
          The test message did not arrive, so nothing changed. Is the app in that channel?
        </Alert>
      )}
      {!setUp && <EmptyState placement="inline">It has not been set up yet.</EmptyState>}
      {setUp && channels.length === 0 && (
        <EmptyState placement="inline">
          No channels to choose from. Invite the app in Slack, in the channel itself, or try again
          later.
        </EmptyState>
      )}
      {channels.length > 0 &&
        topics.map((topic) => <TopicRow key={topic.topic} topic={topic} channels={channels} />)}
    </SettingsSection>
  )
}
