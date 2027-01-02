/** For a browser that didn't tell its own, such as one without JavaScript. */
const DEFAULT_TIME_ZONE = 'UTC'

/** The visitor's time zone, from the cookie that common/web/ui/public/time-zone.js sets. */
export function visitorTimeZone(request: Request): string {
  const cookie = /(?:^|;\s*)time_zone=([^;]+)/.exec(request.headers.get('Cookie') ?? '')
  if (!cookie) return DEFAULT_TIME_ZONE
  try {
    const timeZone = decodeURIComponent(cookie[1])
    return new Intl.DateTimeFormat('en', { timeZone }).resolvedOptions().timeZone
  } catch {
    return DEFAULT_TIME_ZONE
  }
}
