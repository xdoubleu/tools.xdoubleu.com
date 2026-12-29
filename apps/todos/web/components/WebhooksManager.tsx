import { ConfirmDelete } from '@platform/components/ConfirmDelete'
import { Alert } from '@/components/ui/alert'
import { Card } from '@/components/ui/card'
import { Button } from '@/components/ui/button'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { Input } from '@/components/ui/input'
import { EmptyState } from '@/components/ui/states'
import type { Schemas } from '../lib/api.server'
import type { WebhookSecret } from '../lib/webhooks.server'

type Webhook = Schemas['Webhook']

const hookUrl = (origin: string, id: string) => `${origin}/todos/hooks/${id}`

interface WebhookRowProps {
  webhook: Webhook
  origin: string
}

function WebhookRow({ webhook, origin }: WebhookRowProps) {
  const id = `webhook-${webhook.id}`
  const url = hookUrl(origin, webhook.id)
  return (
    <GroupedListItem id={id} className="py-0">
      <div className="flex min-h-11 min-w-0 flex-1 flex-col justify-center gap-1 py-2">
        <span className="break-words font-medium">{webhook.name}</span>
        <Input readOnly value={url} aria-label={`URL for ${webhook.name}`} className="font-mono" />
      </div>
      <details className="open:basis-full open:pb-2">
        <summary
          aria-label={`Edit ${webhook.name}`}
          className="inline-flex min-h-11 cursor-pointer items-center px-3 text-sm text-muted"
        >
          Edit
        </summary>
        <form method="post" className="flex gap-2">
          <Input type="hidden" name="kind" value="webhook" readOnly />
          <Input type="hidden" name="id" value={webhook.id} readOnly />
          <Input type="hidden" name="anchor" value={id} readOnly />
          <Input
            name="name"
            aria-label={`New name for ${webhook.name}`}
            defaultValue={webhook.name}
            maxLength={100}
            required
          />
          <Button type="submit" name="intent" value="rename" variant="secondary">
            Rename
          </Button>
        </form>
        <form method="post" className="mt-2">
          <Input type="hidden" name="kind" value="webhook" readOnly />
          <Input type="hidden" name="id" value={webhook.id} readOnly />
          <Input type="hidden" name="anchor" value={id} readOnly />
          <Button type="submit" name="intent" value="rotate" variant="secondary">
            Rotate token
          </Button>
        </form>
        <ConfirmDelete
          what="webhook"
          note="Future deliveries to it stop."
          fields={{ kind: 'webhook', id: webhook.id, anchor: id }}
        />
      </details>
    </GroupedListItem>
  )
}

interface WebhooksManagerProps {
  projectId: string
  origin: string
  webhooks: Webhook[]
  error?: string
  secret?: WebhookSecret
}

/** A project's webhooks: add, rename, rotate and delete them above its list or board. */
export function WebhooksManager({
  projectId,
  origin,
  webhooks,
  error,
  secret
}: WebhooksManagerProps) {
  const secretUrl = secret ? hookUrl(origin, secret.id) : ''
  return (
    <Card variant="inset" padding="none" className="mb-6 scroll-mt-[40dvh]">
      <details id="webhooks" open={error || secret ? true : undefined}>
        <summary className="flex min-h-11 cursor-pointer items-center px-4 text-sm font-medium text-muted">
          Webhooks
        </summary>
        <div className="space-y-3 px-4 pb-4">
          <form method="post" className="flex gap-2">
            <Input type="hidden" name="kind" value="webhook" readOnly />
            <Input type="hidden" name="projectId" value={projectId} readOnly />
            <Input type="hidden" name="anchor" value="webhooks" readOnly />
            <Input
              name="name"
              aria-label="New webhook"
              placeholder="New webhook"
              maxLength={100}
              autoComplete="off"
              required
            />
            <Button type="submit" name="intent" value="add">
              Add
            </Button>
          </form>
          {error && <Alert tone="danger">{error}</Alert>}
          {secret && (
            <Alert tone="success" className="space-y-2">
              <p className="font-medium">{`Token for “${secret.name}”`}</p>
              <p className="break-all">
                <span className="font-medium">URL: </span>
                <code>{secretUrl}</code>
              </p>
              <p className="break-all">
                <span className="font-medium">Token: </span>
                <code>{secret.token}</code>
              </p>
              <p>
                {`The token is shown only once. Clients send it as `}
                <code>{`Authorization: Bearer ${secret.token}`}</code>
              </p>
            </Alert>
          )}
          {webhooks.length === 0 ? (
            <EmptyState placement="inline">No webhooks yet.</EmptyState>
          ) : (
            <GroupedList aria-label="Webhooks">
              {webhooks.map((webhook) => (
                <WebhookRow key={webhook.id} webhook={webhook} origin={origin} />
              ))}
            </GroupedList>
          )}
        </div>
      </details>
    </Card>
  )
}
