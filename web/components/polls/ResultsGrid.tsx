import { Answer, type PollOption, type Vote } from '@/lib/gen/polls/v1/polls_pb'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow
} from '@/components/ui/table'
import { formatDateTime } from '@/lib/dates'
import { countAnswers } from '@/lib/polls/votes'

const SYMBOL: Record<Answer, string> = {
  [Answer.UNSPECIFIED]: '–',
  [Answer.YES]: 'Yes',
  [Answer.MAYBE]: 'Maybe',
  [Answer.NO]: 'No'
}

/** Options as rows, voters as columns, with yes/maybe/no counts per option. */
export default function ResultsGrid({ options, votes }: { options: PollOption[]; votes: Vote[] }) {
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
              <TableCell>{formatDateTime(o.startsAt)}</TableCell>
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
