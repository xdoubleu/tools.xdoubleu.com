import { showDateTime } from '@platform/lib/times'
import { Badge } from '@/components/ui/badge'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow
} from '@/components/ui/table'
import type { Schemas } from '../lib/api.server'
import { ANSWERS, countAnswers } from '../lib/votes'

type Option = Schemas['Option']
type Vote = Schemas['Vote']

function answerOf(vote: Vote, optionId: string): string {
  const answer = vote.answers.find((a) => a.optionId === optionId)?.answer
  return ANSWERS.find((a) => a.value === answer)?.label ?? '–'
}

type ResultsGridProps = {
  options: Option[]
  votes: Vote[]
  /** Ids of the winning options of a closed poll. */
  winners?: string[]
  timeZone: string
}

/** Options as rows, voters as columns, with yes/maybe/no counts per option; winners are marked. */
export default function ResultsGrid({ options, votes, winners = [], timeZone }: ResultsGridProps) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Option</TableHead>
          {votes.map((v) => (
            <TableHead key={v.id}>{v.name}</TableHead>
          ))}
          <TableHead>Total</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {options.map((o) => {
          const counts = countAnswers(votes, o.id)
          return (
            <TableRow key={o.id}>
              <TableCell>
                {showDateTime(o.startsAt, timeZone)}
                {winners.includes(o.id) && (
                  <Badge variant="success" className="ml-2">
                    Winner
                  </Badge>
                )}
              </TableCell>
              {votes.map((v) => (
                <TableCell key={v.id}>{answerOf(v, o.id)}</TableCell>
              ))}
              <TableCell>{`${counts.yes} yes · ${counts.maybe} maybe · ${counts.no} no`}</TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}

type TallyTableProps = {
  options: Option[]
  tallies: Schemas['Tally'][]
  /** Ids of the winning options of a closed poll. */
  winners?: string[]
  timeZone: string
}

/** Answer counts per option, for polls that hide who voted what. */
export function TallyTable({ options, tallies, winners = [], timeZone }: TallyTableProps) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Option</TableHead>
          <TableHead>Total</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {options.map((o) => {
          const t = tallies.find((x) => x.optionId === o.id)
          return (
            <TableRow key={o.id}>
              <TableCell>
                {showDateTime(o.startsAt, timeZone)}
                {winners.includes(o.id) && (
                  <Badge variant="success" className="ml-2">
                    Winner
                  </Badge>
                )}
              </TableCell>
              <TableCell>{`${t?.yes ?? 0} yes · ${t?.maybe ?? 0} maybe · ${t?.no ?? 0} no`}</TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}
