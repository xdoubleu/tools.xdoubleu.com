import { Button } from '@/components/ui/button'
import { Field } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'
import { StatusSelect } from './StatusSelect'

type ManualFormProps = { shelves: string[] }

/** Adds a book that no site knows. */
export const ManualForm = ({ shelves }: ManualFormProps) => (
  <form method="post" className="space-y-4">
    <Field label="Title" htmlFor="title">
      <Input id="title" name="title" maxLength={1000} required />
    </Field>
    <Field label="Author" htmlFor="author">
      <Input id="author" name="author" maxLength={1000} />
    </Field>
    <Field label="ISBN-13" htmlFor="isbn13">
      <Input id="isbn13" name="isbn13" inputMode="numeric" maxLength={20} />
    </Field>
    <Field label="Address of a cover" htmlFor="cover-url">
      <Input id="cover-url" name="cover-url" type="url" maxLength={2000} />
    </Field>
    <Field label="Description" htmlFor="description">
      <Textarea id="description" name="description" rows={4} />
    </Field>
    <Field label="Shelf" htmlFor="status">
      <StatusSelect shelves={shelves} id="status" name="status" />
    </Field>
    <Button type="submit">Add book</Button>
  </form>
)
