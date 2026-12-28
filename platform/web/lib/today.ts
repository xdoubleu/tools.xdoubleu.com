/** The day it is now in a time zone, as YYYY-MM-DD. */
export const todayIn = (timeZone: string) => Temporal.Now.plainDateISO(timeZone).toString()
