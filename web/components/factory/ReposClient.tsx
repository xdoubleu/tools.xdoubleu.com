import { useState } from 'react'
import { GitHubAccess, type Repo } from '@/lib/gen/factory/v1/factory_pb'
import { repoLabel } from '@/lib/factory/board'
import { useFactoryActions, useFactoryRepos } from '@/hooks/useFactory'
import RepoDialog from '@/components/factory/RepoDialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Alert } from '@/components/ui/alert'
import { ConfirmDialog } from '@/components/ui/dialog'
import { GroupedList, GroupedListItem } from '@/components/ui/grouped-list'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import { PageContainer } from '@/components/ui/page-container'
import AppSections from '@/components/AppSections'
import FactoryConfigNav from '@/components/factory/FactoryConfigNav'
import { PageHeader } from '@/components/ui/page-header'

type AccessStatusProps = { repo: Repo }

/** Whether the GitHub App can push to the repo, with the fix when it can't. */
function AccessStatus({ repo }: AccessStatusProps) {
  if (repo.githubAccess === GitHubAccess.COVERED) {
    return (
      <Badge variant="success" className="mt-1">
        GitHub App installed
      </Badge>
    )
  }
  if (repo.githubAccess !== GitHubAccess.NOT_COVERED) return null
  return (
    <p className="mt-1 text-xs">
      <Badge variant="warn">Not installed on GitHub</Badge>{' '}
      <span className="text-muted">Jobs are refused until the App can push to it.</span>
      {repo.githubInstallUrl && (
        <>
          {' '}
          <Button asChild variant="link" className="text-xs">
            <a href={repo.githubInstallUrl} target="_blank" rel="noopener noreferrer">
              Add it on GitHub
            </a>
          </Button>
        </>
      )}
    </p>
  )
}

/** The repos the factory runs jobs for, with their settings. */
export default function ReposClient() {
  const { data, error, isLoading } = useFactoryRepos()
  // `null` is closed, `undefined` adds a repo, a repo edits it.
  const [editing, setEditing] = useState<Repo | undefined | null>(null)
  const { archiveRepo } = useFactoryActions()
  const [removing, setRemoving] = useState<Repo | null>(null)
  const [pending, setPending] = useState(false)
  const [failure, setFailure] = useState('')

  const confirmRemove = async (repo: Repo) => {
    setPending(true)
    setFailure('')
    try {
      await archiveRepo(repo.id)
      setRemoving(null)
    } catch {
      setFailure("Couldn't remove the repo. Try again.")
    } finally {
      setPending(false)
    }
  }

  return (
    <PageContainer size="narrow">
      <PageHeader
        title="Repos"
        actions={<Button onClick={() => setEditing(undefined)}>Add repo</Button>}
      />
      <AppSections app="factory" />
      <FactoryConfigNav />
      {failure && <Alert tone="danger">{failure}</Alert>}
      {error && !data && <ErrorState what="repos" />}
      {isLoading && !data && <LoadingState label="repos" />}
      {data && data.repos.length === 0 && <EmptyState>No repos yet.</EmptyState>}
      {data && data.repos.length > 0 && (
        <GroupedList aria-label="Repos">
          {data.repos.map((repo) => (
            <GroupedListItem key={repo.id}>
              <div className="min-w-0 flex-1">
                <p className="break-words font-medium">{repoLabel(repo)}</p>
                <p className="text-xs text-muted">
                  {repo.defaultBranch} · {repo.timeLimitMinutes} min
                </p>
                <AccessStatus repo={repo} />
              </div>
              <div className="flex shrink-0 flex-wrap justify-end gap-2">
                <Button variant="secondary" onClick={() => setEditing(repo)}>
                  Edit
                </Button>
                <Button variant="secondary" onClick={() => setRemoving(repo)}>
                  Remove
                </Button>
              </div>
            </GroupedListItem>
          ))}
        </GroupedList>
      )}
      {removing && (
        <ConfirmDialog
          open
          onOpenChange={() => setRemoving(null)}
          title={`Remove ${repoLabel(removing)}?`}
          description="The repo leaves this list. Its tasks stay on the board but become read-only, its routines are disabled, its queued jobs are cancelled, and no job is picked up for it. Linked pull requests stay on GitHub and are no longer tracked. Adding the same repo again is refused."
          confirmLabel="Remove repo"
          pendingLabel="Removing…"
          destructive
          pending={pending}
          onConfirm={() => void confirmRemove(removing)}
        />
      )}
      {editing !== null && <RepoDialog repo={editing} onClose={() => setEditing(null)} />}
    </PageContainer>
  )
}
