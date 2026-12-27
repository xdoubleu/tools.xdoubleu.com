/** The zone this server reads and shows times in, the same for everyone. */
export function timeZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone
}
