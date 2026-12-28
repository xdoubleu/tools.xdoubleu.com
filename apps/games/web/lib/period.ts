function dayIn(text: string | null): Temporal.PlainDate | undefined {
  try {
    return text ? Temporal.PlainDate.from(text) : undefined
  } catch {
    return undefined
  }
}

/** The period that an address asks for; without a good one it is the year up to today. */
export function readPeriod(params: URLSearchParams, today: string) {
  const to = dayIn(params.get('to')) ?? Temporal.PlainDate.from(today)
  const from = dayIn(params.get('from')) ?? to.subtract({ years: 1 })
  return { from: from.toString(), to: to.toString() }
}
