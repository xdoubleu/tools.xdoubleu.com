import { useState, type SetStateAction } from 'react'

/** The fields of one form as one state; `set(key)` returns that field's setter. */
export function useFormFields<T extends object>(initial: () => T) {
  const [form, setForm] = useState(initial)
  const set =
    <K extends keyof T>(key: K) =>
    (value: SetStateAction<T[K]>) =>
      setForm((current) => ({
        ...current,
        // eslint-disable-next-line @typescript-eslint/no-unsafe-type-assertion -- an updater is a function
        [key]: typeof value === 'function' ? (value as (prev: T[K]) => T[K])(current[key]) : value
      }))
  return [form, set] as const
}
