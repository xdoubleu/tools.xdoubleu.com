import {
  createContext,
  forwardRef,
  useContext,
  type InputHTMLAttributes,
  type HTMLAttributes
} from 'react'
import { cn } from '@/lib/cn'

interface RadioGroupContextValue {
  name: string
  value?: string
  defaultValue?: string
  onChange?: (value: string) => void
}

const RadioGroupContext = createContext<RadioGroupContextValue | null>(null)

const radioClass =
  'h-4 w-4 rounded-full border border-border bg-surface text-accent cursor-pointer transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 focus-visible:ring-offset-1 disabled:pointer-events-none disabled:opacity-50'

function useRadioGroup() {
  const ctx = useContext(RadioGroupContext)
  if (!ctx) throw new Error('RadioGroupItem must be inside RadioGroup')
  return ctx
}

type DivProps = Omit<HTMLAttributes<HTMLDivElement>, 'onChange' | 'defaultValue'>

interface RadioGroupProps extends DivProps {
  name: string
  /** The selected value, together with `onChange`. */
  value?: string
  /** The value selected at first, for a form the browser posts itself. */
  defaultValue?: string
  onChange?: (value: string) => void
}

function RadioGroup({
  name,
  value,
  defaultValue,
  onChange,
  className,
  children,
  ...props
}: RadioGroupProps) {
  return (
    <RadioGroupContext.Provider value={{ name, value, defaultValue, onChange }}>
      <div role="radiogroup" className={cn('flex flex-col gap-2', className)} {...props}>
        {children}
      </div>
    </RadioGroupContext.Provider>
  )
}

interface RadioGroupItemProps extends Omit<
  InputHTMLAttributes<HTMLInputElement>,
  'type' | 'name' | 'checked' | 'onChange'
> {
  value: string
  label: string
}

/** One labelled radio inside a `RadioGroup`. Use `Radio` for a custom layout. */
const RadioGroupItem = forwardRef<HTMLInputElement, RadioGroupItemProps>(
  ({ value, label, className, id, ...props }, ref) => {
    const ctx = useRadioGroup()
    const inputId = id ?? `${ctx.name}-${value}`
    return (
      <label
        htmlFor={inputId}
        className="inline-flex min-h-11 items-center gap-2 cursor-pointer select-none"
      >
        <input
          ref={ref}
          id={inputId}
          type="radio"
          name={ctx.name}
          value={value}
          {...(ctx.onChange
            ? { checked: ctx.value === value, onChange: () => ctx.onChange?.(value) }
            : { defaultChecked: ctx.defaultValue === value })}
          className={cn(radioClass, className)}
          {...props}
        />
        <span className="text-sm">{label}</span>
      </label>
    )
  }
)

RadioGroupItem.displayName = 'RadioGroupItem'

/**
 * One option of a `RadioGroup` as a large button, for answering many short questions on a
 * phone. `className` styles the button; use `has-checked:` for the chosen one.
 */
function RadioGroupButton({ value, label, className, ...props }: RadioGroupItemProps) {
  const ctx = useRadioGroup()
  return (
    <label
      className={cn(
        'relative flex min-h-12 flex-1 cursor-pointer select-none items-center justify-center rounded-xl border border-border bg-surface text-sm font-medium transition-colors hover:bg-hover has-focus-visible:ring-2 has-focus-visible:ring-accent',
        className
      )}
    >
      {/* Over the whole button, so the browser's "choose one" message points at it. */}
      <input
        type="radio"
        name={ctx.name}
        value={value}
        {...(ctx.onChange
          ? { checked: ctx.value === value, onChange: () => ctx.onChange?.(value) }
          : { defaultChecked: ctx.defaultValue === value })}
        className="absolute inset-0 cursor-pointer opacity-0"
        {...props}
      />
      {label}
    </label>
  )
}

type RadioProps = Omit<InputHTMLAttributes<HTMLInputElement>, 'type'>

/** A bare styled radio for call sites that supply their own label and layout. */
const Radio = forwardRef<HTMLInputElement, RadioProps>(({ className, ...props }, ref) => (
  <input ref={ref} type="radio" className={cn(radioClass, className)} {...props} />
))

Radio.displayName = 'Radio'

export { RadioGroup, RadioGroupItem, RadioGroupButton, Radio }
export type { RadioGroupProps, RadioGroupItemProps, RadioProps }
