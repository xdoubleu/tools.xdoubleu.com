import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import type { ItemDraft, ModuleDraft } from '../lib/draft'
import type { Finding } from '../lib/editor.server'
import { itemTarget, type Kind } from '../lib/edits'
import { EditButton, LinkPicker } from './LinkPicker'

export interface RowsProps {
  /** What can be linked from here. */
  kinds: Kind[]
  finding?: Finding
}

interface ItemRowProps extends RowsProps {
  module: number
  index: number
  item: ItemDraft
}

type KeptProps = { at: string; item: ItemDraft }

/** What a row has that isn't changed here. */
function Kept({ at, item }: KeptProps) {
  return (
    <>
      {item.completed && <Input type="hidden" name={`${at}.completed`} value="1" readOnly />}
      <Input type="hidden" name={`${at}.due`} value={item.due} readOnly />
      <Input type="hidden" name={`${at}.bookId`} value={item.bookId} readOnly />
      <Input type="hidden" name={`${at}.bookTitle`} value={item.bookTitle} readOnly />
    </>
  )
}

function ItemRow({ module, index, item, kinds, finding }: ItemRowProps) {
  const at = `modules.${module}.items.${index}`
  const target = itemTarget(module, index)
  const name = `step ${index + 1} of module ${module + 1}`
  return (
    <li id={target} aria-label={name} className="scroll-mt-4 space-y-2 py-3">
      <Kept at={at} item={item} />
      <div className="flex flex-wrap gap-2">
        <Input
          name={`${at}.type`}
          aria-label={`Type of ${name}`}
          placeholder="Type, such as read or do"
          list="item-types"
          defaultValue={item.type}
          maxLength={100}
          className="basis-full sm:w-40 sm:basis-auto"
        />
        <Input
          name={`${at}.description`}
          aria-label={`What to do in ${name}`}
          placeholder="What to do"
          defaultValue={item.description}
          maxLength={2000}
          className="min-w-0 basis-full sm:flex-1 sm:basis-0"
        />
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <LinkPicker
          target={target}
          linked={item.bookId ? { kind: 'book', title: item.bookTitle } : undefined}
          kinds={kinds.filter((kind) => kind === 'book')}
          finding={finding}
          row={name}
        />
        <EditButton
          intent={`remove-item:${module}:${index}`}
          at={`module-${module}`}
          label="Remove step"
          name={`Remove ${name}`}
        />
      </div>
    </li>
  )
}

interface ModuleFieldsProps extends RowsProps {
  index: number
  module: ModuleDraft
}

export function ModuleFields({ index, module, ...rows }: ModuleFieldsProps) {
  const at = `modules.${index}`
  return (
    <Card variant="inset" id={`module-${index}`} className="scroll-mt-4">
      <Input type="hidden" name={`${at}.quiz`} value={module.quiz} readOnly />
      <Input type="hidden" name={`${at}.items`} value={module.items.length} readOnly />
      <Input
        name={`${at}.title`}
        aria-label={`Title of module ${index + 1}`}
        placeholder="Module title, such as Month 1"
        defaultValue={module.title}
        maxLength={500}
      />
      <ul className="divide-y divide-border">
        {module.items.map((item, i) => (
          <ItemRow key={i} module={index} index={i} item={item} {...rows} />
        ))}
      </ul>
      <div className="flex flex-wrap gap-2">
        <EditButton
          intent={`add-item:${index}`}
          at={`module-${index}`}
          label="Add step"
          name={`Add a step to module ${index + 1}`}
        />
        <EditButton
          intent={`remove-module:${index}`}
          at="modules"
          label="Remove module"
          name={`Remove module ${index + 1}`}
        />
      </div>
    </Card>
  )
}
