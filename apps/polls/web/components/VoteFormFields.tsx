import { showDateTime } from '@platform/lib/times'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { RadioGroup, RadioGroupButton } from '@/components/ui/radio-group'
import { SectionHeading } from '@/components/ui/section-heading'
import type { Schemas } from '../lib/api.server'
import { ANSWERS, type Answer } from '../lib/votes'
import { answerField, MAX_NAME, type VoteFields } from '../lib/voteForm'

const chosenClass: Record<Answer, string> = {
  yes: 'has-checked:border-success has-checked:bg-success/20',
  maybe: 'has-checked:border-warn has-checked:bg-warn/20',
  no: 'has-checked:border-subtle has-checked:bg-hover'
}

type VoteFormFieldsProps = {
  options: Schemas['Option'][]
  fields: VoteFields
  /** This browser voted before, so saving replaces that vote. */
  voted: boolean
  timeZone: string
}

/** The voting form as a plain HTML form, posted to the page it is on. */
export function VoteFormFields({ options, fields, voted, timeZone }: VoteFormFieldsProps) {
  return (
    <Card>
      <form method="post" action="?" className="space-y-5">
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
            <legend className="mb-2 font-medium">{showDateTime(o.startsAt, timeZone)}</legend>
            <RadioGroup
              name={answerField(o.id)}
              defaultValue={fields.answers[o.id]}
              className="flex-row"
            >
              {ANSWERS.map(({ value, label }) => (
                <RadioGroupButton
                  key={value}
                  value={value}
                  label={label}
                  className={chosenClass[value]}
                  required
                />
              ))}
            </RadioGroup>
          </fieldset>
        ))}
        <Button type="submit" size="lg" className="w-full">
          {voted ? 'Update vote' : 'Submit vote'}
        </Button>
      </form>
    </Card>
  )
}
