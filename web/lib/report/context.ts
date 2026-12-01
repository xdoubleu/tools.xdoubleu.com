import posthog from 'posthog-js'
import { appForPath } from '@/lib/apps'
import { type ReportContext } from '@/lib/gen/factory/v1/reports_pb'
import { breadcrumbTrail } from '@/lib/report/breadcrumbs'

// Matches the shell's `lg` breakpoint, where the sidebar replaces the tab bar.
const MOBILE_QUERY = '(max-width: 1023px)'

/** Where the person is, for a problem report; the replay link is empty until PostHog loads. */
export function reportContext(
  pathname: string
): Pick<
  ReportContext,
  'app' | 'route' | 'trail' | 'replayUrl' | 'viewport' | 'userAgent' | 'mobile'
> {
  return {
    app: appForPath(pathname)?.id ?? '',
    route: pathname,
    trail: breadcrumbTrail(),
    replayUrl: posthog.__loaded ? posthog.get_session_replay_url({ withTimestamp: true }) : '',
    viewport: `${window.innerWidth}x${window.innerHeight}`,
    userAgent: navigator.userAgent,
    mobile: window.matchMedia(MOBILE_QUERY).matches
  }
}
