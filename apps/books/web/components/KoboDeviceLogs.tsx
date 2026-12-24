import { useState } from 'react'
import { useAsyncAction } from '@/hooks/useAsyncAction'
import { useKoboDeviceLogs, useClearKoboDeviceLogs } from '../hooks/useBooks'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/dialog'
import { EmptyState, LoadingState } from '@/components/ui/states'
import { formatDateTime } from '@/lib/dates'

interface KoboDeviceLogsProps {
  deviceId: string
}

function formatLogTime(time: string): string {
  return formatDateTime(time) || time
}

type HeaderSectionProps = {
  label: string
  headers: Record<string, string> | undefined
}

function HeaderSection({ label, headers }: HeaderSectionProps) {
  const rows = Object.entries(headers ?? {})
  if (rows.length === 0) return null
  return (
    <div className="mt-1">
      <p className="text-muted">{label}:</p>
      <ul className="font-mono">
        {rows.map(([name, value]) => (
          <li key={name} className="break-all">
            {name}: {value}
          </li>
        ))}
      </ul>
    </div>
  )
}

export default function KoboDeviceLogs({ deviceId }: KoboDeviceLogsProps) {
  const { data, isLoading, mutate } = useKoboDeviceLogs(deviceId, true)
  const clearLogs = useClearKoboDeviceLogs()
  const { run, pending: clearing, error } = useAsyncAction()
  const [confirming, setConfirming] = useState(false)

  const entries = data?.entries ?? []

  const handleClear = () =>
    run(async () => {
      await clearLogs(deviceId)
      await mutate()
    }, "Couldn't clear the logs. Try again.").finally(() => setConfirming(false))

  return (
    <Card variant="inset" className="mt-3" data-testid="kobo-logs">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
        <p className="min-w-0 flex-1 basis-48 text-xs text-muted">
          Captured in memory only — resets when the server restarts.
        </p>
        <div className="flex items-center gap-2">
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={() => mutate()}
            data-testid="kobo-logs-refresh"
          >
            Refresh
          </Button>
          <Button
            type="button"
            variant="destructive"
            size="sm"
            disabled={clearing || entries.length === 0}
            onClick={() => setConfirming(true)}
            data-testid="kobo-logs-clear"
          >
            Clear
          </Button>
        </div>
      </div>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title="Clear the captured logs?"
        description="Every request captured for this device is deleted."
        confirmLabel="Clear"
        pendingLabel="Clearing…"
        destructive
        pending={clearing}
        onConfirm={() => void handleClear()}
      />

      {error && (
        <Alert tone="danger" className="mb-2">
          {error}
        </Alert>
      )}

      {isLoading ? (
        <LoadingState label="logs" />
      ) : entries.length === 0 ? (
        <EmptyState placement="inline">
          No requests captured yet. Sync your Kobo, then refresh.
        </EmptyState>
      ) : (
        <ul className="space-y-2" data-testid="kobo-logs-list">
          {entries
            .slice()
            .reverse()
            .map((entry, i) => (
              <li key={`${entry.time}-${i}`}>
                <Card padding="sm" className="text-xs">
                  <div className="flex flex-wrap items-center gap-2 font-mono">
                    <span className="font-semibold">{entry.method}</span>
                    <span className="min-w-0 break-all">{entry.path}</span>
                    <span className="text-muted">→ {entry.status}</span>
                    <span className="ml-auto text-muted">{formatLogTime(entry.time)}</span>
                  </div>
                  {entry.query && (
                    <p className="mt-1 break-all font-mono text-muted">?{entry.query}</p>
                  )}
                  <HeaderSection label="Request headers" headers={entry.requestHeaders} />
                  <HeaderSection label="Response headers" headers={entry.responseHeaders} />
                  <HeaderSection label="Upstream headers" headers={entry.upstreamHeaders} />
                  {entry.requestBody && (
                    <div className="mt-1 overflow-x-auto">
                      <p className="text-muted">Request:</p>
                      <pre className="whitespace-pre-wrap break-all font-mono">
                        {entry.requestBody}
                      </pre>
                    </div>
                  )}
                  {entry.responseBody && (
                    <div className="mt-1 overflow-x-auto">
                      <p className="text-muted">Response:</p>
                      <pre className="whitespace-pre-wrap break-all font-mono">
                        {entry.responseBody}
                      </pre>
                    </div>
                  )}
                </Card>
              </li>
            ))}
        </ul>
      )}
    </Card>
  )
}
