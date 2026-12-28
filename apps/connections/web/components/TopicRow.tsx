import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import type { Slack } from '../lib/api.server'
import { topicOf } from '../lib/topics'

type TopicRowProps = { topic: Slack['topics'][number]; channels: Slack['channels'] }

/** One type of message, and the channel it goes to. */
export function TopicRow({ topic: { topic: id, channel }, channels }: TopicRowProps) {
  const topic = topicOf(id)
  if (!topic) return null
  const left = channel !== undefined && !channels.some((c) => c.id === channel)
  return (
    <Card variant="inset" className="space-y-2 text-sm">
      <div>
        <p className="font-medium text-fg">{topic.name}</p>
        <p className="mt-1 text-xs text-muted">{topic.use}</p>
        {left && (
          <p className="mt-1 text-xs text-muted">
            The channel that was chosen is not in this list any more.
          </p>
        )}
      </div>
      <form method="post" className="flex gap-2">
        <Input type="hidden" name="topic" value={id} readOnly />
        <Select
          name="channel"
          defaultValue={left ? '' : (channel ?? '')}
          required
          aria-label={`Channel for ${topic.name}`}
        >
          <option value="">Choose a channel</option>
          {channels.map(({ id: value, name }) => (
            <option key={value} value={value}>{`#${name}`}</option>
          ))}
        </Select>
        <Button type="submit" name="intent" value="channel" aria-label={`Save ${topic.name}`}>
          Save
        </Button>
      </form>
    </Card>
  )
}
