import { useEffect, useRef, useState, type FormEvent } from 'react'
import type { Chat } from '@/lib/gen/factory/v1/factory_pb'
import { harnessEnum, pendingAsk, stateLabel } from '@/lib/factory/chat'
import { useChatSocket } from '@/hooks/useChatSocket'
import { reposOf, repoLabel } from '@/lib/factory/board'
import { useChatActions, useFactoryRepos } from '@/hooks/useFactory'
import ChatHandOffDialog from '@/components/factory/ChatHandOffDialog'
import ChatSummaryDialog from '@/components/factory/ChatSummaryDialog'
import ChatTranscript from '@/components/factory/ChatTranscript'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { ConfirmDialog } from '@/components/ui/dialog'
import { Link } from '@/components/ui/link'
import { Select } from '@/components/ui/select'
import { PageHeader } from '@/components/ui/page-header'
import { SectionHeading } from '@/components/ui/section-heading'
import { Textarea } from '@/components/ui/textarea'

interface ChatViewProps {
  id: string
  /** The chat's row from the list: its report once closed. */
  chat: Chat | undefined
  onLeave: () => void
}

/** One chat: the streamed transcript, a composer pinned above the keyboard, and Close. */
export default function ChatView({ id, chat, onLeave }: ChatViewProps) {
  const { transcript, state, connected } = useChatSocket(id)
  const { send, answer, switchTo, close, attachRepo } = useChatActions()
  const { data: repos } = useFactoryRepos()
  const [attachId, setAttachId] = useState('')
  const [text, setText] = useState('')
  const [pending, setPending] = useState(false)
  const [failed, setFailed] = useState(false)
  const [closing, setClosing] = useState(false)
  const [report, setReport] = useState('')
  const [handingOff, setHandingOff] = useState(false)
  const [handedOff, setHandedOff] = useState<Chat>()
  const bottom = useRef<HTMLDivElement>(null)

  const current = state || chat?.state || ''
  const stopped = current === 'stopped' || !!handedOff
  const canSend =
    current === 'idle' || current === 'asking' || current === 'limited' || current === 'paused'
  const items = transcript.items.length

  useEffect(() => {
    bottom.current?.scrollIntoView?.({ block: 'end' })
  }, [items, transcript.items[items - 1]])

  // The page also grows after a render (the shell's header mounts late): stay at the bottom unless scrolled up.
  useEffect(() => {
    if (typeof ResizeObserver === 'undefined') return
    const root = document.documentElement
    let height = root.scrollHeight
    const observer = new ResizeObserver(() => {
      const atBottom = window.innerHeight + window.scrollY >= height - 64
      height = root.scrollHeight
      if (atBottom) bottom.current?.scrollIntoView?.({ block: 'end' })
    })
    observer.observe(document.body)
    return () => observer.disconnect()
  }, [])

  const question = pendingAsk(transcript.items)

  const answerAsk = async (askId: number, text: string) => {
    await answer(id, text, askId)
  }

  const switchHarness = async (harness: string) => {
    await switchTo(id, harnessEnum(harness))
  }

  const retry = async () => {
    await send(id, 'Continue.')
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    const body = text.trim()
    if (!body || !canSend) return
    setPending(true)
    setFailed(false)
    try {
      await (current === 'asking' ? answer(id, body, question) : send(id, body))
      setText('')
    } catch {
      setFailed(true)
    }
    setPending(false)
  }

  const finish = async (summary = '') => {
    setPending(true)
    setFailed(false)
    try {
      const stoppedChat = await (summary ? close(id, summary) : close(id))
      setReport(stoppedChat?.report ?? '')
      setClosing(false)
    } catch {
      setFailed(true)
    }
    setPending(false)
  }

  const repoList = reposOf(repos)
  const attachTo = attachId || repoList[0]?.id || ''
  const attach = async () => {
    setPending(true)
    setFailed(false)
    try {
      await attachRepo(id, attachTo)
    } catch {
      setFailed(true)
    }
    setPending(false)
  }

  const leftover = report || handedOff?.report || chat?.report || ''
  const handoffTaskId = handedOff?.handoffTaskId || chat?.handoffTaskId || ''
  const branch = handedOff?.branch || chat?.branch || ''
  const canHandOff = !stopped && !!chat?.repoId && current !== 'paused'

  return (
    <>
      <PageHeader
        title="Chat"
        breadcrumb={[{ label: 'Chats', href: '/factory/chat' }, { label: 'Chat' }]}
        actions={
          <>
            <Badge variant={stopped ? 'secondary' : 'success'}>
              {current ? stateLabel(current) : 'Starting'}
            </Badge>
            {canHandOff && (
              <Button variant="secondary" onClick={() => setHandingOff(true)}>
                Hand off as task
              </Button>
            )}
            {!stopped && (
              <Button variant="destructive" onClick={() => setClosing(true)}>
                Close chat
              </Button>
            )}
          </>
        }
      />
      {chat && !chat.repoId && !stopped && (
        <Card variant="inset" padding="md" className="mb-3 space-y-2" data-testid="attach-repo">
          <Select
            aria-label="Repo to attach"
            value={attachTo}
            onChange={(e) => setAttachId(e.target.value)}
          >
            {repoList.map((repo) => (
              <option key={repo.id} value={repo.id}>
                {repoLabel(repo)}
              </option>
            ))}
          </Select>
          <Button variant="secondary" onClick={() => void attach()} disabled={pending || !attachTo}>
            Attach repo
          </Button>
        </Card>
      )}
      {!connected && !stopped && (
        <Alert tone="warn" className="mb-3">
          Reconnecting…
        </Alert>
      )}
      {(current === '' || (current === 'idle' && items === 0)) && !stopped && (
        <p className="mb-3 text-sm text-muted" role="status">
          {current === '' ? 'Starting…' : 'Ready. Say what you want done.'}
        </p>
      )}
      <ChatTranscript
        items={transcript.items}
        open={!stopped}
        onAnswer={answerAsk}
        onSwitch={switchHarness}
        onRetry={retry}
      />
      {stopped && (
        <Card variant="inset" padding="md" className="mt-4 space-y-2" data-testid="chat-report">
          <SectionHeading>Left behind</SectionHeading>
          <p className="break-words text-sm">{leftover || 'No report was recorded.'}</p>
          {handoffTaskId && (
            <p className="break-words text-sm">
              Handed off as a Backlog task
              {branch && (
                <>
                  {' '}
                  on branch <code className="break-all">{branch}</code>
                </>
              )}
              . <Link href={`/factory?task=${handoffTaskId}`}>Open the task</Link>
            </p>
          )}
          <Button variant="secondary" onClick={onLeave}>
            Back to chats
          </Button>
        </Card>
      )}
      {!stopped && (
        <form
          onSubmit={(e) => void submit(e)}
          className="sticky bottom-[calc(var(--tab-bar-height)+env(safe-area-inset-bottom))] mt-4 space-y-2 bg-bg py-2 lg:bottom-0"
        >
          {failed && <Alert tone="danger">That didn&apos;t go through. Try again.</Alert>}
          <div className="flex items-end gap-2">
            <Textarea
              aria-label={current === 'asking' ? 'Your answer' : 'Message'}
              rows={2}
              className="flex-1"
              value={text}
              disabled={!canSend || pending}
              placeholder={canSend ? 'Message the agent' : stateLabel(current)}
              onChange={(e) => setText(e.target.value)}
            />
            <Button type="submit" disabled={!canSend || pending || text.trim() === ''}>
              {current === 'asking' ? 'Answer' : 'Send'}
            </Button>
          </div>
        </form>
      )}
      {/* After the composer, with the shell's bottom padding as margin, so the newest item clears it. */}
      <div
        ref={bottom}
        className="scroll-mb-[calc(var(--tab-bar-height)+env(safe-area-inset-bottom)+1.5rem)] lg:scroll-mb-6"
      />
      {chat?.taskId && (
        <ChatSummaryDialog
          open={closing}
          state={current}
          items={transcript.items}
          send={(text) => send(id, text)}
          pending={pending}
          failed={failed}
          onOpenChange={setClosing}
          onPost={(summary) => void finish(summary)}
        />
      )}
      {handingOff && chat && (
        <ChatHandOffDialog
          chat={chat}
          onClose={() => setHandingOff(false)}
          onHandedOff={setHandedOff}
        />
      )}
      <ConfirmDialog
        open={closing && !chat?.taskId}
        onOpenChange={setClosing}
        title="Close this chat?"
        description="The agent stops. Anything it left uncommitted or unpushed is reported afterwards."
        confirmLabel="Close chat"
        pendingLabel="Closing…"
        destructive
        pending={pending}
        onConfirm={() => void finish()}
      />
    </>
  )
}
