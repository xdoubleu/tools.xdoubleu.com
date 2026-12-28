/** The order of a store's categories after one was added, removed or moved. */
export function changeAisles(ids: string[], id: string, intent: string): string[] {
  const rest = ids.filter((one) => one !== id)
  const step = { up: -1, down: 1 }[intent]
  if (step === undefined) return intent === 'add' ? [...rest, id] : rest
  const at = ids.indexOf(id)
  // Someone took it out in the meantime.
  if (at < 0) return ids
  return rest.toSpliced(Math.max(at + step, 0), 0, id)
}
