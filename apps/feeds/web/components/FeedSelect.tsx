import { Select, type SelectProps } from '@/components/ui/select'

interface FeedSelectProps extends Omit<SelectProps, 'name'> {
  /** The names of the feeds by ID. */
  names: Record<string, string>
}

/** One feed, or all of them. */
export function FeedSelect({ names, ...props }: FeedSelectProps) {
  return (
    <Select name="feed" {...props}>
      <option value="">All feeds</option>
      {Object.entries(names).map(([id, name]) => (
        <option key={id} value={id}>
          {name}
        </option>
      ))}
    </Select>
  )
}
