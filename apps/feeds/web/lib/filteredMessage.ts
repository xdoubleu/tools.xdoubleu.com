/** Reports how many existing items a new rule filtered. */
export function filteredMessage(count: number): string {
  if (count === 0) return 'Rule added. No existing items matched.'
  return `Filtered ${count} existing ${count === 1 ? 'item' : 'items'}.`
}
