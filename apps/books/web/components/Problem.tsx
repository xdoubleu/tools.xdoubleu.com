import { Alert } from '@/components/ui/alert'

type Attempt = { error: string }
type ProblemProps = { attempt?: Attempt }

/** What went wrong with the form that was just sent. */
export const Problem = ({ attempt }: ProblemProps) =>
  attempt ? (
    <Alert tone="danger" className="mb-4">
      {attempt.error}
    </Alert>
  ) : null
