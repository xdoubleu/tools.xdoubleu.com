import { useState } from 'react'
import { Harness, type Task } from '@/lib/gen/factory/v1/factory_pb'
import { stateLabel } from '@/lib/factory/chat'
import { useChatActions, useFactoryChats, useFactoryRunners } from '@/hooks/useFactory'
import { useRouter } from '@/hooks/navigation'
import { Alert } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'

const chatPath = (id: string) => `/factory/chat?chat=${encodeURIComponent(id)}`

/** Starts a chat on the task's repo, seeded with the task, and lists the task's chats. */
export default function TaskChats({ task }: { task: Task }) {
  const router = useRouter()
  const { start } = useChatActions()
  const { data: chats } = useFactoryChats()
  const { data: runners } = useFactoryRunners()
  const [pending, setPending] = useState(false)
  const [failed, setFailed] = useState(false)

  const runner = runners?.runners.find((r) => r.online && r.revokedAt === '')
  const mine = chats?.chats.filter((c) => c.taskId === task.id) ?? []

  const begin = async () => {
    setPending(true)
    setFailed(false)
    try {
      const chat = await start(task.repoId, Harness.OPENCODE, runner?.id ?? '', task.id)
      if (chat) router.push(chatPath(chat.id))
    } catch {
      setFailed(true)
    }
    setPending(false)
  }

  return (
    <Card variant="inset" padding="md" className="space-y-2" aria-label="Chats">
      {mine.map((chat) => (
        <div key={chat.id} className="flex items-center gap-2" data-testid="task-chat">
          <p className="min-w-0 flex-1 truncate text-sm">{chat.lastMessage || 'Chat'}</p>
          <Badge variant={chat.state === 'stopped' ? 'secondary' : 'success'}>
            {stateLabel(chat.state)}
          </Badge>
          <Button variant="secondary" onClick={() => router.push(chatPath(chat.id))}>
            {chat.state === 'stopped' ? 'View' : 'Resume'}
          </Button>
        </div>
      ))}
      {runners && !runner && <Alert tone="warn">No runner is online to host a chat.</Alert>}
      {failed && (
        <Alert tone="danger">Couldn&apos;t start the chat. Check the runner and try again.</Alert>
      )}
      <Button
        variant="secondary"
        onClick={() => void begin()}
        disabled={pending || !task.repoId || !runner}
      >
        {pending ? 'Starting…' : 'Chat'}
      </Button>
    </Card>
  )
}
