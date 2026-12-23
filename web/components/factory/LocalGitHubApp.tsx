import { useState, type FormEvent } from 'react'
import useSWR from 'swr'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { SettingsSection } from '@/components/ui/settings-section'
import { Textarea } from '@/components/ui/textarea'
import { sendLocalGitHubApp, type GitHubAppStatus } from '@/lib/factory/localGitHubApp'
import { swrKeys } from '@/lib/swrKeys'

type LocalGitHubAppProps = { onClose: () => void }

/**
 * The local app's GitHub App: its id and private key, kept in the Keychain. With
 * one, pushes use scoped tokens and merged pull requests are tracked; without,
 * tracking is off and this says why.
 */
export default function LocalGitHubApp({ onClose }: LocalGitHubAppProps) {
  const { data, mutate } = useSWR<GitHubAppStatus, Error>(swrKeys.localGitHubApp, () =>
    sendLocalGitHubApp('GET')
  )
  const [appId, setAppId] = useState('')
  const [privateKey, setPrivateKey] = useState('')
  const [webhookSecret, setWebhookSecret] = useState('')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)

  async function save(e: FormEvent) {
    e.preventDefault()
    setSaving(true)
    setError('')
    try {
      await mutate(sendLocalGitHubApp('PUT', { appId, privateKey, webhookSecret }), {
        revalidate: false
      })
      setPrivateKey('')
      setWebhookSecret('')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not save')
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Settings</DialogTitle>
        </DialogHeader>
        <SettingsSection
          title="GitHub app"
          description="With an App, pushes use a token scoped to one repo, merged pull requests move their task to Testing, and the board shows whether a change is deployed."
          actions={
            data && (
              <Badge variant={data.configured ? 'success' : 'secondary'}>
                {data.configured ? `App ${data.appId}` : 'Not set'}
              </Badge>
            )
          }
        >
          {data && !data.configured && data.reason && <Alert tone="warn">{data.reason}</Alert>}
          {data?.configured && (
            <p className="text-sm text-muted">
              {data.webhook
                ? 'The webhook is on: point the App at /github-webhook where this app is reachable.'
                : 'No webhook secret: pull requests are polled every few minutes.'}
            </p>
          )}
          <form onSubmit={save} className="space-y-3">
            <Field label="App id" htmlFor="gh-app-id">
              <Input id="gh-app-id" value={appId} onChange={(e) => setAppId(e.target.value)} />
            </Field>
            <Field
              label="Private key (PEM)"
              htmlFor="gh-app-key"
              hint="Stored in the Keychain and never shown again."
            >
              <Textarea
                id="gh-app-key"
                rows={4}
                value={privateKey}
                onChange={(e) => setPrivateKey(e.target.value)}
              />
            </Field>
            <Field
              label="Webhook secret (optional)"
              htmlFor="gh-app-webhook"
              hint="Only when the App can reach this app over the internet."
            >
              <Input
                id="gh-app-webhook"
                type="password"
                value={webhookSecret}
                onChange={(e) => setWebhookSecret(e.target.value)}
              />
            </Field>
            {error && <Alert tone="danger">{error}</Alert>}
            <Button type="submit" disabled={saving || !appId.trim() || !privateKey.trim()}>
              {data?.configured ? 'Replace App' : 'Save App'}
            </Button>
          </form>
        </SettingsSection>
      </DialogContent>
    </Dialog>
  )
}
