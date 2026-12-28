import { Link } from '@/components/ui/link'
import { useState } from 'react'
import { Alert } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { FieldError } from '@/components/ui/field-error'
import { SettingsSection } from '@/components/ui/settings-section'
import { ConfirmDialog } from '@/components/ui/dialog'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Select } from '@/components/ui/select'
import { EmptyState, ErrorState, LoadingState } from '@/components/ui/states'
import {
  useCreateFilterRule,
  useDeleteFilterRule,
  useFeeds,
  useFilterRules
} from '../hooks/useFeeds'
import { feedLabel } from '../lib/feedLabel'
import { filteredMessage } from '../lib/filteredMessage'
import { createRuleErrorMessage } from '../lib/filterRuleMessages'
import { FilterRuleKind } from '@/lib/gen/feeds/v1/feeds_pb'
import type { FilterRule } from '@/lib/gen/feeds/v1/feeds_pb'

function kindLabel(kind: FilterRuleKind): string {
  return kind === FilterRuleKind.CATEGORY ? 'Category' : 'Title contains'
}

type RuleRowProps = { rule: FilterRule; scope: string }

function RuleRow({ rule, scope }: RuleRowProps) {
  const deleteRule = useDeleteFilterRule()
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const kind = kindLabel(rule.kind)

  const remove = async () => {
    setBusy(true)
    setFailed(false)
    try {
      await deleteRule(rule.id)
    } catch {
      setFailed(true)
      setBusy(false)
      setConfirming(false)
    }
  }

  return (
    <li>
      <Card variant="inset" className="flex items-center gap-2">
        <div className="min-w-0 flex-1">
          <p className="break-words text-sm font-medium">{rule.value}</p>
          <div className="flex flex-wrap items-center gap-x-1 text-xs text-muted">
            <span className="break-words">
              {kind} · {scope} ·{' '}
            </span>
            <Button asChild variant="link">
              <Link
                href={
                  rule.feedId ? `/feeds?sheet=hidden&feed=${rule.feedId}` : '/feeds?sheet=hidden'
                }
              >
                {rule.filteredCount} filtered
              </Link>
            </Button>
          </div>
          <FieldError>{failed && 'Deleting the rule failed.'}</FieldError>
        </div>
        <Button
          size="sm"
          variant="destructive"
          disabled={busy}
          aria-label={`Delete rule ${kind}: ${rule.value}`}
          onClick={() => setConfirming(true)}
        >
          Delete
        </Button>
      </Card>
      <ConfirmDialog
        open={confirming}
        onOpenChange={setConfirming}
        title={`Delete the rule “${rule.value}”?`}
        description="Items it already hid stay hidden; new matching items show up again."
        confirmLabel="Delete"
        pendingLabel="Deleting…"
        destructive
        pending={busy}
        onConfirm={() => void remove()}
      />
    </li>
  )
}

type SaveStatus = { ok: boolean; message: string }

// Rules hiding feed items by category or title, per feed or across all feeds.
export default function FeedFilterRulesCard() {
  const { data: feedsData } = useFeeds()
  const { data, error, isLoading } = useFilterRules()
  const createRule = useCreateFilterRule()
  const [feedId, setFeedId] = useState('')
  const [kind, setKind] = useState<FilterRuleKind>(FilterRuleKind.TITLE)
  const [value, setValue] = useState('')
  const [busy, setBusy] = useState(false)
  const [status, setStatus] = useState<SaveStatus | null>(null)

  const feeds = feedsData?.feeds ?? []
  const rules = data?.rules ?? []
  const scopeOf = (rule: FilterRule) => {
    if (!rule.feedId) return 'All feeds'
    const feed = feeds.find((f) => f.id === rule.feedId)
    return feed ? feedLabel(feed) : 'Unknown feed'
  }

  const submit = async () => {
    if (!value.trim() || busy) return
    setBusy(true)
    setStatus(null)
    try {
      const resp = await createRule({ feedId, kind, value: value.trim() })
      setStatus({ ok: true, message: filteredMessage(resp.rule?.filteredCount ?? 0) })
      setValue('')
    } catch (err) {
      setStatus({ ok: false, message: createRuleErrorMessage(err) })
    } finally {
      setBusy(false)
    }
  }

  return (
    <SettingsSection
      title="Filter rules"
      description="Hide items from the inbox, unread counts and stats. A new rule also hides matching unread items you already have; read, bookmarked and dismissed items are never touched."
    >
      <div className="space-y-4">
        <form
          className="grid grid-cols-1 gap-3 sm:grid-cols-2"
          onSubmit={(e) => {
            e.preventDefault()
            void submit()
          }}
        >
          <Field label="Applies to" htmlFor="filter-rule-scope">
            <Select
              id="filter-rule-scope"
              value={feedId}
              onChange={(e) => setFeedId(e.target.value)}
            >
              <option value="">All feeds</option>
              {feeds.map((feed) => (
                <option key={feed.id} value={feed.id}>
                  {feedLabel(feed)}
                </option>
              ))}
            </Select>
          </Field>
          <Field label="Match" htmlFor="filter-rule-kind">
            <Select
              id="filter-rule-kind"
              value={String(kind)}
              onChange={(e) => setKind(Number(e.target.value) as FilterRuleKind)}
            >
              <option value={String(FilterRuleKind.TITLE)}>Title contains</option>
              <option value={String(FilterRuleKind.CATEGORY)}>Category</option>
            </Select>
          </Field>
          <Field
            label="Value"
            htmlFor="filter-rule-value"
            hint="Matched ignoring case; a category must match exactly."
            className="sm:col-span-2"
          >
            <Input
              id="filter-rule-value"
              value={value}
              maxLength={200}
              onChange={(e) => setValue(e.target.value)}
            />
          </Field>
          <div className="sm:col-span-2">
            <Button type="submit" disabled={busy || !value.trim()}>
              {busy ? 'Adding…' : 'Add rule'}
            </Button>
          </div>
        </form>
        {status && <Alert tone={status.ok ? 'success' : 'danger'}>{status.message}</Alert>}

        {isLoading && <LoadingState label="filter rules" placement="inline" />}
        {error && <ErrorState what="filter rules" placement="inline" />}
        {!isLoading && !error && rules.length === 0 && (
          <EmptyState placement="inline">No filter rules yet.</EmptyState>
        )}
        {rules.length > 0 && (
          <ul className="space-y-2">
            {rules.map((rule) => (
              <RuleRow key={rule.id} rule={rule} scope={scopeOf(rule)} />
            ))}
          </ul>
        )}
      </div>
    </SettingsSection>
  )
}
