import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import type { Schemas } from '../lib/api.server'

/** What was answered, and how it went. */
interface QuizAttempt {
  answers: number[]
  result: Schemas['QuizResult']
}

interface QuestionProps {
  number: number
  question: Schemas['Question']
  chosen?: number
  correct?: boolean
}

function Question({ number, question, chosen, correct }: QuestionProps) {
  const graded = correct !== undefined
  return (
    <fieldset disabled={graded} className="space-y-1">
      <legend className="break-words text-sm font-medium">{`${number + 1}. ${question.prompt}`}</legend>
      <RadioGroup name={`q${number}`} defaultValue={String(chosen)}>
        {question.options.map((option, i) => (
          <RadioGroupItem key={i} value={String(i)} label={option} required />
        ))}
      </RadioGroup>
      {graded && (
        <Badge variant={correct ? 'success' : 'danger'}>{correct ? 'Correct' : 'Wrong'}</Badge>
      )}
    </fieldset>
  )
}

type OutcomeProps = { path: string; result: Schemas['QuizResult'] }

function Outcome({ path, result }: OutcomeProps) {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Badge variant={result.passed ? 'success' : 'warn'}>
        {result.passed
          ? 'Passed — module complete'
          : `Not quite — ${result.percent}% (every answer has to be right)`}
      </Badge>
      {result.passed ? (
        <Button asChild>
          <a href={`/${path}`}>Back to the path</a>
        </Button>
      ) : (
        <Button asChild variant="secondary">
          <a href="?">Retake</a>
        </Button>
      )}
    </div>
  )
}

interface QuizProps {
  path: string
  module: Schemas['Module']
  attempt?: QuizAttempt
}

/** A module's questions; all of them right completes the module's checkpoint. */
export function Quiz({ path, module, attempt }: QuizProps) {
  if (module.quizPassed && !attempt) {
    return <Badge variant="success">Passed — module complete</Badge>
  }
  return (
    <form method="post" className="space-y-5">
      <p className="text-sm text-muted">Answer every question right to complete the module.</p>
      {module.quiz.map((question, i) => (
        <Question
          key={i}
          number={i}
          question={question}
          chosen={attempt?.answers[i]}
          correct={attempt?.result.correct[i]}
        />
      ))}
      {attempt ? (
        <Outcome path={path} result={attempt.result} />
      ) : (
        <Button type="submit">Check answers</Button>
      )}
    </form>
  )
}
