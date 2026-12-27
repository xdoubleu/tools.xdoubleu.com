import { showDateTime } from '@platform/lib/times'
import { Answer, type OptionTally, type PollOption, type Vote } from '@/lib/gen/polls/v1/polls_pb'
import { Badge } from '@/components/ui/badge'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow
} from '@/components/ui/table'
import { countAnswers } from '../lib/votes'

const SYMBOL: Record<Answer, string> = {
  [Answer.UNSPECIFIED]: '–',
  [Answer.YES]: 'Yes',
  [Answer.MAYBE]: 'Maybe',
  [Answer.NO]: 'No'
}

type ResultsGridProps = {
  options: PollOption[]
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
                <TableCell key={v.id}>
                  {SYMBOL[v.answers.find((a) => a.optionId === o.id)?.answer ?? Answer.UNSPECIFIED]}
                </TableCell>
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
  options: PollOption[]
  tallies: OptionTally[]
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
