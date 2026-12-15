import { useEffect, useRef } from 'react'
import useSWR, { useSWRConfig } from 'swr'
import { swrKeys } from '@/lib/swrKeys'
import { createServiceClient } from '@/lib/client'
import { AgentAccountService } from '@/lib/gen/factory/v1/agent_accounts_pb'
import { ChatService, RepoService, TaskService } from '@/lib/gen/factory/v1/factory_pb'
import { MonitoringService } from '@/lib/gen/factory/v1/monitoring_pb'
import { RunnerAdminService } from '@/lib/gen/factory/v1/runners_pb'
import type {
  GetTaskResponse,
  Harness,
  ListChatsResponse,
  JobEvent,
  ListReposResponse,
  ListRoutinesResponse,
  ListTasksResponse,
  TaskPriority,
  TaskStatus,
  WaitParams
} from '@/lib/gen/factory/v1/factory_pb'
import type { ListAgentAccountsResponse } from '@/lib/gen/factory/v1/agent_accounts_pb'
import type { GetMonitoringResponse } from '@/lib/gen/factory/v1/monitoring_pb'
import type { ListRunnersResponse } from '@/lib/gen/factory/v1/runners_pb'
import { JOB_POLL_MS, jobActive } from '@/lib/factory/board'
import { LOG_POLL_MS } from '@/lib/factory/joblog'

/** What a move into Waiting records. */
export type WaitFields = Pick<WaitParams, 'kind' | 'taskIds' | 'text' | 'reviewAt'>

export function useFactoryTasks() {
  const client = createServiceClient(TaskService)
  return useSWR<ListTasksResponse, Error>(swrKeys.factoryTasks, () => client.listTasks({}))
}

export function useFactoryRepos() {
  const client = createServiceClient(RepoService)
  return useSWR<ListReposResponse, Error>(swrKeys.factoryRepos, () => client.listRepos({}))
}

/** The agent accounts, to name the actors on the board. Shares the user-management cache. */
export function useFactoryAgents() {
  const client = createServiceClient(AgentAccountService)
  return useSWR<ListAgentAccountsResponse, Error>(swrKeys.userManagementAgents, () =>
    client.listAgentAccounts({})
  )
}

/** The routines with their newest job, refreshed while any job is on the way. */
export function useFactoryRoutines() {
  const client = createServiceClient(TaskService)
  return useSWR<ListRoutinesResponse, Error>(
    swrKeys.factoryRoutines,
    () => client.listRoutines({}),
    {
      refreshInterval: (data) =>
        data?.routines.some((r) => jobActive(r.lastJob)) ? JOB_POLL_MS : 0
    }
  )
}

/** Every chat, newest first. */
export function useFactoryChats() {
  const client = createServiceClient(ChatService)
  return useSWR<ListChatsResponse, Error>(swrKeys.factoryChats, () =>
    client.listChats({ activeOnly: false })
  )
}

/** Chat writes; each revalidates the chat list. */
export function useChatActions() {
  const client = createServiceClient(ChatService)
  const { mutate } = useSWRConfig()
  return {
    start: async (repoId: string, harness: Harness, runnerId: string, taskId = '') => {
      const { chat } = await client.startChat({ repoId, harness, runnerId, taskId })
      await mutate(swrKeys.factoryChats)
      return chat
    },
    /** Attaches a repo to a repo-less chat; the chat continues in place. */
    attachRepo: async (id: string, repoId: string) => {
      const { chat } = await client.attachChatRepo({ id, repoId })
      await mutate(swrKeys.factoryChats)
      return chat
    },
    send: (id: string, text: string) => client.sendChatMessage({ id, text }),
    /** Answers the chat's question card `askId`, or with 0 a question asked in prose. */
    answer: (id: string, text: string, askId = 0) => client.answerChat({ id, text, askId }),
    /** Continues a limited chat on another harness. */
    switchTo: (id: string, harness: Harness) => client.switchChat({ id, harness, model: '' }),
    /** Closes the chat; the runner reports what it left behind. A summary is posted on the chat's task. */
    close: async (id: string, summary = '') => {
      const { chat } = await client.stopChat({ id, report: '', summary })
      await mutate(swrKeys.factoryChats)
      return chat
    },
    /** Closes the chat and files its changes as a Backlog task; `title` names a new task. */
    handOff: async (id: string, title: string, report: string) => {
      const res = await client.handOffChat({ id, title, report })
      await mutate(swrKeys.factoryChats)
      await mutate(swrKeys.factoryTasks)
      return res
    }
  }
}

/** How often the runner's state is refreshed: a little under its 45 s online window. */
export const RUNNER_POLL_MS = 15_000

/** The runners, refreshed on a timer so the board shows when one drops offline. */
export function useFactoryRunners() {
  const client = createServiceClient(RunnerAdminService)
  return useSWR<ListRunnersResponse, Error>(swrKeys.factoryRunners, () => client.listRunners({}), {
    refreshInterval: RUNNER_POLL_MS
  })
}

/** The release the served runner binary was built from; empty when none is published. */
export function useRunnerRelease() {
  return useSWR<string, Error>(swrKeys.factoryRunnerRelease, async () => {
    const res = await fetch(swrKeys.factoryRunnerRelease, { cache: 'no-store' })
    return res.ok ? (await res.text()).trim() : ''
  })
}

/** One task with its comments; no fetch without an id. */
export function useFactoryTask(id: string | null) {
  const client = createServiceClient(TaskService)
  return useSWR<GetTaskResponse, Error>(
    id ? swrKeys.factoryTask(id) : null,
    () => client.getTask({ id: id ?? '' }),
    // Refreshed while its newest job is on the way, so the sheet shows it finish.
    { refreshInterval: (data) => (jobActive(data?.jobs[0]) ? JOB_POLL_MS : 0) }
  )
}

/** The server returns at most this many events per call. */
const EVENTS_PAGE = 500

/**
 * Keeps the longest read of a job's log: overlapping fetches (a refresh while
 * one is in flight) finish in any order, and a slower one must not roll back.
 */
function remember(cache: Map<string, JobEvent[]>, jobId: string, events: JobEvent[]): JobEvent[] {
  const longest = cache.get(jobId)
  if (longest && longest.length > events.length) return longest
  cache.set(jobId, events)
  return events
}

/**
 * A job's log, fetched a page at a time after the last event seen, so a poll
 * costs what is new. Refreshed while the job is active, and once more when it
 * stops, to pick up what it said last.
 */
export function useJobLog(jobId: string | null, active: boolean) {
  const client = createServiceClient(TaskService)
  const kept = useRef(new Map<string, JobEvent[]>())

  const result = useSWR<JobEvent[], Error, ReturnType<typeof swrKeys.factoryJobEvents> | null>(
    jobId ? swrKeys.factoryJobEvents(jobId) : null,
    async ([, id]) => {
      let events = kept.current.get(id) ?? []
      for (;;) {
        const afterSeq = events.at(-1)?.seq ?? 0
        const page = (await client.listJobEvents({ jobId: id, afterSeq })).events
        events = remember(kept.current, id, [...events, ...page])
        if (page.length < EVENTS_PAGE) return events
      }
    },
    { refreshInterval: active ? LOG_POLL_MS : 0 }
  )

  const { mutate } = result
  const wasActive = useRef(active)
  useEffect(() => {
    if (wasActive.current && !active) void mutate()
    wasActive.current = active
  }, [active, mutate])

  return result
}

interface TaskFields {
  title: string
  body: string
  priority: TaskPriority
  labels: string[]
}

export interface RoutineFields {
  name: string
  repoId: string
  enabled: boolean
  intervalMinutes: number
}

export interface RepoFields {
  owner: string
  name: string
  defaultBranch: string
  autoPickup: boolean
  requireReview: boolean
  timeLimitMinutes: number
  sentryProjects: string[]
  redPrLabel: string
  redPrBranchPrefix: string
}

const isFactoryKey = (key: unknown) => {
  const path: unknown = Array.isArray(key) ? key[0] : key
  return typeof path === 'string' && path.startsWith('/factory/')
}

/** Board writes; each revalidates the board and every open task. */
export function useFactoryActions() {
  const client = createServiceClient(TaskService)
  const repoClient = createServiceClient(RepoService)
  const runnerClient = createServiceClient(RunnerAdminService)
  const { mutate } = useSWRConfig()
  const refresh = () => mutate(isFactoryKey)

  return {
    create: async (fields: TaskFields & { repoId: string }) => {
      const { task } = await client.createTask(fields)
      await refresh()
      return task
    },
    update: async (id: string, fields: TaskFields) => {
      await client.updateTask({ id, ...fields })
      await refresh()
    },
    /** `wait` is required, and only read, when moving into Waiting. */
    move: async (id: string, status: TaskStatus, wait?: WaitFields) => {
      await client.moveTask({ id, status, wait })
      await refresh()
    },
    comment: async (taskId: string, body: string) => {
      await client.addComment({ taskId, body })
      await refresh()
    },
    /** Queues a job for the task; refused unless the body was last edited in a browser. */
    run: async (taskId: string) => {
      try {
        await client.runTask({ taskId })
      } finally {
        // A refusal still comments on the task and moves it to Needs you.
        await refresh()
      }
    },
    /** Pauses or resumes auto pickup for the whole board; resuming takes a human in a browser. */
    setPickupPaused: async (paused: boolean) => {
      await client.setPickupPaused({ paused })
      await refresh()
    },
    /** Cancels the task's queued or running job; the runner stops on its next check-in. */
    stop: async (taskId: string) => {
      await client.stopJob({ taskId })
      await refresh()
    },
    /** Creates the routine or changes its flag and interval; a human in a browser only. */
    saveRoutine: async (fields: RoutineFields) => {
      await client.saveRoutine(fields)
      await refresh()
    },
    /** Queues the routine's job now, even when it is disabled. */
    runRoutine: async (name: string) => {
      try {
        await client.runRoutine({ name })
      } finally {
        await refresh()
      }
    },
    /** Cancels the routine's queued or running job. */
    stopRoutine: async (name: string) => {
      await client.stopRoutine({ name })
      await refresh()
    },
    /** Deletes the routine; its past jobs stay. */
    deleteRoutine: async (name: string) => {
      await client.deleteRoutine({ name })
      await refresh()
    },
    createRepo: async (repo: RepoFields) => {
      await repoClient.createRepo({ repo })
      await refresh()
    },
    updateRepo: async (id: string, repo: RepoFields) => {
      await repoClient.updateRepo({ repo: { id, ...repo } })
      await refresh()
    },
    /** Replaces the repo's alert webhook secret and returns it, which is shown once. */
    regenerateAlertSecret: async (id: string) => {
      const { secret } = await repoClient.regenerateAlertSecret({ id })
      await refresh()
      return secret
    },
    /** Removes the repo from the board; its tasks stay read-only and no job runs for it. */
    archiveRepo: async (id: string) => {
      await repoClient.archiveRepo({ id })
      await refresh()
    },
    /** Returns the new runner and its pairing code, which is shown once. */
    createRunner: async (name: string, totpCode: string) => {
      const created = await runnerClient.createRunner({ name, totpCode })
      await refresh()
      return created
    },
    revokeRunner: async (id: string) => {
      await runnerClient.revokeRunner({ id })
      await refresh()
    }
  }
}

/** The open issues of the factory, Sentry and GitHub, read on each visit. */
export function useFactoryMonitoring() {
  const client = createServiceClient(MonitoringService)
  return useSWR<GetMonitoringResponse, Error>(swrKeys.factoryMonitoring, () =>
    client.getMonitoring({})
  )
}
