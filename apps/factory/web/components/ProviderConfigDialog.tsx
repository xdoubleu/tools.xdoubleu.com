import { useEffect, useState } from 'react'
import { useProviderOptions, useSetProviderConfig } from '../hooks/useConnections'
import type { ProviderConfigInput } from '../hooks/useConnections'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogClose,
  DialogFooter
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Select } from '@/components/ui/select'
import { Checkbox } from '@/components/ui/checkbox'
import { Field } from '@/components/ui/field'
import { EmptyState, LoadingState } from '@/components/ui/states'
import { Alert } from '@/components/ui/alert'
import { useFormFields } from '@/hooks/useFormFields'

const PROVIDER_LABELS: Record<string, string> = {
  github: 'GitHub',
  sentry: 'Sentry'
}

interface ProviderConfigDialogProps {
  provider: string
  open: boolean
  onOpenChange: (open: boolean) => void
}

export default function ProviderConfigDialog({
  provider,
  open,
  onOpenChange
}: ProviderConfigDialogProps) {
  const fetchOptions = useProviderOptions()
  const setProviderConfig = useSetProviderConfig()

  const [loading, setLoading] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  const [options, setOptions] = useFormFields(() => ({
    repos: [] as string[],
    orgs: [] as string[],
    projects: [] as string[]
  }))
  const { repos, orgs, projects } = options
  const setRepos = setOptions('repos')
  const setOrgs = setOptions('orgs')
  const setProjects = setOptions('projects')
  const [picked, setPicked] = useFormFields(() => ({
    repo: '',
    org: '',
    selectedProjects: [] as string[]
  }))
  const { repo, org, selectedProjects } = picked
  const setRepo = setPicked('repo')
  const setOrg = setPicked('org')
  const setSelectedProjects = setPicked('selectedProjects')

  useEffect(() => {
    if (!open) return
    setError('')
    setRepo('')
    setOrg('')
    setProjects([])
    setSelectedProjects([])
    setLoading(true)

    fetchOptions(provider)
      .then((resp) => {
        setRepos(resp.repos)
        setOrgs(resp.sentryOrgs)
      })
      .catch((e) => setError(e instanceof Error ? e.message : 'Failed to load options.'))
      .finally(() => setLoading(false))
  }, [open, provider, fetchOptions])

  const handleOrgChange = (nextOrg: string) => {
    setOrg(nextOrg)
    setProjects([])
    setSelectedProjects([])
    if (!nextOrg) return

    setLoading(true)
    fetchOptions(provider, nextOrg)
      .then((resp) => setProjects(resp.sentryProjects))
      .catch((e) => setError(e instanceof Error ? e.message : 'Failed to load projects.'))
      .finally(() => setLoading(false))
  }

  const toggleProject = (project: string) => {
    setSelectedProjects((prev) =>
      prev.includes(project) ? prev.filter((p) => p !== project) : [...prev, project]
    )
  }

  const canSave = provider === 'github' ? repo !== '' : org !== '' && selectedProjects.length > 0

  const handleSave = async () => {
    let config: ProviderConfigInput
    if (provider === 'github') {
      config = { config: { case: 'github', value: { repo } } }
    } else {
      config = {
        config: { case: 'sentry', value: { org, projects: selectedProjects } }
      }
    }

    setSaving(true)
    setError('')
    try {
      await setProviderConfig(provider, config)
      onOpenChange(false)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Failed to save configuration.')
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent side="sheet">
        <DialogHeader>
          <DialogTitle>Configure {PROVIDER_LABELS[provider] ?? provider}</DialogTitle>
          <DialogClose aria-label="Close">x</DialogClose>
        </DialogHeader>

        {loading ? (
          <LoadingState placement="inline" />
        ) : (
          <div className="space-y-4">
            {provider === 'github' && (
              <Field label="Repository" htmlFor="provider-repo">
                <Select id="provider-repo" value={repo} onChange={(e) => setRepo(e.target.value)}>
                  <option value="">Select a repository…</option>
                  {repos.map((r) => (
                    <option key={r} value={r}>
                      {r}
                    </option>
                  ))}
                </Select>
              </Field>
            )}

            {provider === 'sentry' && (
              <>
                <Field label="Organization" htmlFor="provider-org">
                  <Select
                    id="provider-org"
                    value={org}
                    onChange={(e) => handleOrgChange(e.target.value)}
                  >
                    <option value="">Select an organization…</option>
                    {orgs.map((o) => (
                      <option key={o} value={o}>
                        {o}
                      </option>
                    ))}
                  </Select>
                </Field>

                {org !== '' && (
                  <div role="group" aria-labelledby="provider-projects">
                    <p id="provider-projects" className="mb-1 text-sm text-subtle">
                      Projects
                    </p>
                    {projects.length === 0 ? (
                      <EmptyState placement="inline">No projects found in {org}.</EmptyState>
                    ) : (
                      <div className="flex flex-col gap-2">
                        {projects.map((p) => (
                          <Checkbox
                            key={p}
                            id={`project-${p}`}
                            label={p}
                            checked={selectedProjects.includes(p)}
                            onChange={() => toggleProject(p)}
                          />
                        ))}
                      </div>
                    )}
                  </div>
                )}
              </>
            )}
          </div>
        )}

        {error && (
          <Alert tone="danger" className="mt-3">
            {error}
          </Alert>
        )}

        <DialogFooter>
          <Button variant="ghost" disabled={saving} onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button onClick={() => void handleSave()} disabled={saving || loading || !canSave}>
            {saving ? 'Saving…' : 'Save'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
