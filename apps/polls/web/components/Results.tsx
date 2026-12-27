import { showDateTime } from '@platform/lib/times'
import { Badge } from '@/components/ui/badge'
import { Card } from '@/components/ui/card'
import { cn } from '@/lib/cn'
import type { Schemas } from '../lib/api.server'
import { ANSWERS, countAnswers, votersByAnswer, type Answer } from '../lib/votes'

const barClass: Record<Answer, string> = {
  yes: 'bg-success',
  maybe: 'bg-warn',
  no: 'bg-border'
}

type Counts = Record<Answer, number>
type BarProps = { counts: Counts }

function Bar({ counts }: BarProps) {
  return (
    <div aria-hidden className="flex h-2 gap-0.5 overflow-hidden rounded-lg bg-hover">
      {ANSWERS.map(({ value }) => (
        <span key={value} className={barClass[value]} style={{ flexGrow: counts[value] }} />
      ))}
    </div>
  )
}

type VotersProps = { votes: Schemas['Vote'][]; optionId: string }

function Voters({ votes, optionId }: VotersProps) {
  return (
    <dl className="space-y-0.5 text-sm">
      {votersByAnswer(votes, optionId).map(({ label, names }) => (
        <div key={label} className="flex gap-2">
          <dt className="w-20 shrink-0 text-muted">{label}</dt>
          <dd className="ph-no-capture min-w-0 break-words">{names.join(', ')}</dd>
        </div>
      ))}
    </dl>
  )
}

type ResultsProps = {
  options: Schemas['Option'][]
  votes: Schemas['Vote'][]
  /** Only the counts, for a poll that hides who voted what. */
  tallies?: Schemas['Tally'][]
  /** Ids of the winning options of a closed poll. */
  winners: string[]
  timeZone: string
}

/** Every date with its answers: a bar, the counts and, unless hidden, who gave them. */
export function Results({ options, votes, tallies, winners, timeZone }: ResultsProps) {
  return (
    <ul className="space-y-3">
      {options.map((o) => {
        const tally = tallies?.find((t) => t.optionId === o.id)
        const counts: Counts = tally ?? countAnswers(votes, o.id)
        const won = winners.includes(o.id)
        return (
          <li key={o.id}>
            <Card className={cn('space-y-3', won && 'ring-2 ring-success')}>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="font-semibold">
                  {showDateTime(o.startsAt, timeZone)}
                  {won && (
                    <Badge variant="success" className="ml-2">
                      Winner
                    </Badge>
                  )}
                </h3>
                <p className="text-sm text-muted">
                  {`${counts.yes} yes · ${counts.maybe} maybe · ${counts.no} no`}
                </p>
              </div>
              <Bar counts={counts} />
              {!tallies && <Voters votes={votes} optionId={o.id} />}
            </Card>
          </li>
        )
      })}
    </ul>
  )
}
