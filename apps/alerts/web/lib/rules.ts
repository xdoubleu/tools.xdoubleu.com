import type { Schemas } from './api.server'
import { text } from './forms'

export type Destination = Schemas['Rule']['destination']

export interface DestinationOption {
  value: Destination
  label: string
}

export const DESTINATIONS: DestinationOption[] = [
  { value: 'board', label: 'Todos board' },
  { value: 'slack', label: 'Slack' },
  { value: 'both', label: 'Todos board and Slack' }
]

export const PRIORITIES = [
  { value: 0, label: 'No priority' },
  { value: 4, label: 'P1 · Urgent' },
  { value: 3, label: 'P2 · High' },
  { value: 2, label: 'P3 · Medium' },
  { value: 1, label: 'P4 · Low' }
] as const

export interface RuleDraft {
  name: string
  enabled: boolean
  matchSource: string
  matchRule: string
  matchSeverity: string
  destination: Destination
  todosHookId: string
  section: string
  labels: string
  priority: number
}

/** The rule's form as shown, including the labels field as typed. */
export function ruleDraft(rule: Schemas['Rule']): RuleDraft {
  return {
    name: rule.name,
    enabled: rule.enabled,
    matchSource: rule.matchSource,
    matchRule: rule.matchRule,
    matchSeverity: rule.matchSeverity,
    destination: rule.destination,
    todosHookId: rule.todosHookId ?? '',
    section: rule.section,
    labels: rule.labels.join(', '),
    priority: rule.priority
  }
}

export const NEW_RULE: RuleDraft = {
  name: '',
  enabled: true,
  matchSource: '',
  matchRule: '',
  matchSeverity: '',
  destination: 'board',
  todosHookId: '',
  section: '',
  labels: '',
  priority: 0
}

function destinationOf(value: string): Destination {
  return value === 'slack' || value === 'both' ? value : 'board'
}

function labelsOf(value: string): string[] {
  const seen = new Set<string>()
  const labels: string[] = []
  for (const part of value.split(',')) {
    const label = part.trim()
    if (label && !seen.has(label)) {
      seen.add(label)
      labels.push(label)
    }
  }
  return labels
}

/** Reads the rule form and returns both what was typed and the body for the API. */
export interface RuleRead {
  draft: RuleDraft
  body: Schemas['NewRuleBody']
}

export function readRule(form: FormData): RuleRead {
  const draft: RuleDraft = {
    name: text(form, 'name'),
    enabled: form.has('enabled'),
    matchSource: text(form, 'matchSource'),
    matchRule: text(form, 'matchRule'),
    matchSeverity: text(form, 'matchSeverity'),
    destination: destinationOf(text(form, 'destination')),
    todosHookId: text(form, 'todosHookId'),
    section: text(form, 'section'),
    labels: text(form, 'labels'),
    priority: Number(text(form, 'priority')) || 0
  }
  const body: Schemas['NewRuleBody'] = {
    name: draft.name,
    enabled: draft.enabled,
    destination: draft.destination,
    labels: labelsOf(draft.labels),
    priority: draft.priority,
    ...(draft.matchSource ? { matchSource: draft.matchSource } : {}),
    ...(draft.matchRule ? { matchRule: draft.matchRule } : {}),
    ...(draft.matchSeverity ? { matchSeverity: draft.matchSeverity } : {}),
    ...(draft.todosHookId ? { todosHookId: draft.todosHookId } : {}),
    ...(draft.section ? { section: draft.section } : {})
  }
  return { draft, body }
}

/** "Source: any · Rule: any · Severity: any", or only what the rule matches. */
export function matchSummary(rule: Schemas['Rule']): string {
  return [
    `Source: ${rule.matchSource || 'any'}`,
    `Rule: ${rule.matchRule || 'any'}`,
    `Severity: ${rule.matchSeverity || 'any'}`
  ].join(' · ')
}

export function destinationLabel(destination: Destination): string {
  return DESTINATIONS.find((one) => one.value === destination)?.label ?? destination
}

export function priorityLabel(priority: number): string {
  return PRIORITIES.find((one) => one.value === priority)?.label ?? String(priority)
}
