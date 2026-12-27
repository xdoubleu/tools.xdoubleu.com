import { showDateTime } from '@platform/lib/times'
import { type PollOption } from '@/lib/gen/polls/v1/polls_pb'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { SectionHeading } from '@/components/ui/section-heading'
import { ANSWERS } from '../lib/votes'
import { answerField, MAX_NAME, type VoteFields } from '../lib/voteForm'

type VoteFormFieldsProps = {
  options: PollOption[]
  fields: VoteFields
  /** This browser voted before, so saving replaces that vote. */
  voted: boolean
  timeZone: string
}

/** The voting form as a plain HTML form, posted to the page it is on. */
export function VoteFormFields({ options, fields, voted, timeZone }: VoteFormFieldsProps) {
  return (
    <Card>
      <form method="post" action="?" className="space-y-4">
        <SectionHeading>{voted ? 'Your vote' : 'Vote'}</SectionHeading>
        <Field label="Your name" htmlFor="name">
          <Input
            id="name"
            name="name"
            defaultValue={fields.name}
            maxLength={MAX_NAME}
            autoComplete="given-name"
            required
          />
        </Field>
        {options.map((o) => (
          <fieldset key={o.id}>
            <legend className="text-sm font-medium">{showDateTime(o.startsAt, timeZone)}</legend>
            <RadioGroup
              name={answerField(o.id)}
              defaultValue={fields.answers[o.id]}
              className="flex-row gap-6"
            >
              {ANSWERS.map((a) => (
                <RadioGroupItem key={a.value} value={String(a.value)} label={a.label} required />
              ))}
            </RadioGroup>
          </fieldset>
        ))}
        <Button type="submit">{voted ? 'Update vote' : 'Submit vote'}</Button>
      </form>
    </Card>
  )
}
