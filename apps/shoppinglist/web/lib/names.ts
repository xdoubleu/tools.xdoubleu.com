type NamedEntry = { id: string; name: string }

/** Case-insensitive name clash, as the API's unique indexes enforce. */
export function hasName(list: NamedEntry[], name: string, exceptId = ''): boolean {
  const lower = name.toLowerCase()
  return list.some((e) => e.id !== exceptId && e.name.toLowerCase() === lower)
}
