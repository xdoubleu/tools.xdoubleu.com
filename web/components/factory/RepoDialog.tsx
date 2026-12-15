import { useState, type FormEvent } from 'react'
import { Code, ConnectError } from '@connectrpc/connect'
import { type Repo } from '@/lib/gen/factory/v1/factory_pb'
import { useFactoryActions } from '@/hooks/useFactory'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'

const DEFAULT_LIMIT_MINUTES = 60
const MIN_LIMIT_MINUTES = 1
const MAX_LIMIT_MINUTES = 1440
// The red-PR scope a new repo starts with: Renovate's label and agent branches.
const DEFAULT_RED_PR_LABEL = 'dependencies'
const DEFAULT_RED_PR_PREFIX = 'claude/'

function failureMessage(err: unknown): string {
  const code = ConnectError.from(err).code
  if (code === Code.AlreadyExists) return 'That repo is already configured.'
  if (code === Code.InvalidArgument) return ConnectError.from(err).rawMessage
  return "Couldn't save the repo. Try again."
}

interface RepoDialogProps {
  /** Editing this repo; absent adds one. */
  repo?: Repo
  onClose: () => void
}

/** Add or edit sheet for a repo and the settings its jobs run with. */
export default function RepoDialog({ repo, onClose }: RepoDialogProps) {
  const { createRepo, updateRepo, regenerateAlertSecret } = useFactoryActions()
  const [owner, setOwner] = useState(repo?.owner ?? '')
  const [name, setName] = useState(repo?.name ?? '')
  const [branch, setBranch] = useState(repo?.defaultBranch ?? 'main')
  const [autoPickup, setAutoPickup] = useState(repo?.autoPickup ?? false)
  const [requireReview, setRequireReview] = useState(repo?.requireReview ?? false)
  const [limit, setLimit] = useState(String(repo?.timeLimitMinutes ?? DEFAULT_LIMIT_MINUTES))
  const [sentryProjects, setSentryProjects] = useState((repo?.sentryProjects ?? []).join(', '))
  const [redPrLabel, setRedPrLabel] = useState(repo?.redPrLabel ?? DEFAULT_RED_PR_LABEL)
  const [redPrPrefix, setRedPrPrefix] = useState(repo?.redPrBranchPrefix ?? DEFAULT_RED_PR_PREFIX)
  const [pending, setPending] = useState(false)
  const [alertSecretSet, setAlertSecretSet] = useState(repo?.alertSecretSet ?? false)
  // Shown once, right after it is generated; the server keeps only its hash.
  const [alertSecret, setAlertSecret] = useState('')
  const [failure, setFailure] = useState('')
  const minutes = Number(limit)
  // A blank field is 0, which fails the minimum.
  const limitValid =
    Number.isInteger(minutes) && minutes >= MIN_LIMIT_MINUTES && minutes <= MAX_LIMIT_MINUTES

  const alertUrl = repo ? `${window.location.origin}/api/factory/alerts/${repo.id}` : ''

  const regenerate = async () => {
    if (!repo) return
    setFailure('')
    try {
      setAlertSecret(await regenerateAlertSecret(repo.id))
      setAlertSecretSet(true)
    } catch {
      setFailure("Couldn't generate the alert secret. Try again.")
    }
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setPending(true)
    setFailure('')
    const fields = {
      owner,
      name,
      defaultBranch: branch,
      autoPickup,
      requireReview,
      timeLimitMinutes: minutes,
      sentryProjects: sentryProjects
        .split(',')
        .map((p) => p.trim())
        .filter(Boolean),
      redPrLabel,
      redPrBranchPrefix: redPrPrefix
    }
    try {
      if (repo) await updateRepo(repo.id, fields)
      else await createRepo(fields)
      onClose()
    } catch (err) {
      setFailure(failureMessage(err))
      setPending(false)
    }
  }

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent side="sheet" className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{repo ? 'Edit repo' : 'Add repo'}</DialogTitle>
        </DialogHeader>
        <form className="space-y-4" onSubmit={(e) => void submit(e)}>
          <Field label="Owner" htmlFor="repo-owner">
            <Input
              id="repo-owner"
              value={owner}
              required
              autoCapitalize="none"
              autoCorrect="off"
              onChange={(e) => setOwner(e.target.value)}
            />
          </Field>
          <Field label="Name" htmlFor="repo-name">
            <Input
              id="repo-name"
              value={name}
              required
              autoCapitalize="none"
              autoCorrect="off"
              onChange={(e) => setName(e.target.value)}
            />
          </Field>
          <Field label="Default branch" htmlFor="repo-branch">
            <Input
              id="repo-branch"
              value={branch}
              autoCapitalize="none"
              autoCorrect="off"
              onChange={(e) => setBranch(e.target.value)}
            />
          </Field>
          <div className="space-y-1">
            <Checkbox
              id="repo-auto-pickup"
              label="Pick up Ready tasks automatically"
              checked={autoPickup}
              onChange={(e) => setAutoPickup(e.target.checked)}
            />
            <p className="text-xs text-muted">
              When the runner is idle it starts the oldest highest-priority Ready task, using its
              text as it was when you moved it to Ready. Pull requests are never merged for you.
            </p>
          </div>
          <div className="space-y-1">
            <Checkbox
              id="repo-require-review"
              label="Require a code review before merging"
              checked={requireReview}
              onChange={(e) => setRequireReview(e.target.checked)}
            />
            <p className="text-xs text-muted">
              Agent pull requests are opened without auto-merge and wait in In review until you
              review and merge them.
            </p>
          </div>
          <Field
            label="Time limit (minutes)"
            htmlFor="repo-limit"
            hint="1 to 1440."
            error={limitValid ? undefined : 'Enter a whole number from 1 to 1440.'}
          >
            <Input
              id="repo-limit"
              type="number"
              inputMode="numeric"
              min={1}
              max={1440}
              value={limit}
              onChange={(e) => setLimit(e.target.value)}
            />
          </Field>
          <Field
            label="Sentry projects"
            htmlFor="repo-sentry-project"
            hint="Comma-separated project slugs (for example backend, frontend) whose issues show for this repo on /monitoring. Each must be one of the projects picked in the Sentry connection."
          >
            <Input
              id="repo-sentry-project"
              value={sentryProjects}
              autoCapitalize="none"
              autoCorrect="off"
              onChange={(e) => setSentryProjects(e.target.value)}
            />
          </Field>
          <Field
            label="Red PR label"
            htmlFor="repo-red-pr-label"
            hint="Open PRs with this label count as red when a check fails."
          >
            <Input
              id="repo-red-pr-label"
              value={redPrLabel}
              autoCapitalize="none"
              autoCorrect="off"
              onChange={(e) => setRedPrLabel(e.target.value)}
            />
          </Field>
          <Field
            label="Red PR branch prefix"
            htmlFor="repo-red-pr-prefix"
            hint="Open PRs from branches starting with this count too, such as agent/."
          >
            <Input
              id="repo-red-pr-prefix"
              value={redPrPrefix}
              autoCapitalize="none"
              autoCorrect="off"
              onChange={(e) => setRedPrPrefix(e.target.value)}
            />
          </Field>
          {repo && (
            <div className="space-y-2">
              <p className="text-sm font-medium">Alert webhook</p>
              <p className="text-xs text-muted">
                POST Alertmanager, Grafana or flat JSON alerts here with the secret as a bearer
                token. Only routines of this repo are queued.
              </p>
              <Input aria-label="Alert webhook URL" value={alertUrl} readOnly />
              {alertSecret && (
                <div className="space-y-2">
                  <Input aria-label="Alert webhook secret" value={alertSecret} readOnly />
                  <p className="text-xs text-muted">Copy it now: it is not shown again.</p>
                  <Button
                    type="button"
                    variant="secondary"
                    onClick={() => void navigator.clipboard.writeText(alertSecret)}
                  >
                    Copy secret
                  </Button>
                </div>
              )}
              <Button type="button" variant="secondary" onClick={() => void regenerate()}>
                {alertSecretSet ? 'Regenerate secret' : 'Generate secret'}
              </Button>
            </div>
          )}
          {failure && <Alert tone="danger">{failure}</Alert>}
          <DialogFooter>
            <Button type="button" variant="secondary" onClick={onClose}>
              Cancel
            </Button>
            <Button
              type="submit"
              disabled={pending || owner.trim() === '' || name.trim() === '' || !limitValid}
            >
              {pending ? 'Saving…' : 'Save'}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
