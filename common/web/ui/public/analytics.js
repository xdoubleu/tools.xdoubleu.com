// Starts PostHog on a page from the server, for the signed-in person its script tag
// names (common/web/server/components/Analytics.tsx). An element with ph-no-capture is
// left out: names of voters, links that let anyone in.
;(function () {
  const { key, host, user } = document.currentScript.dataset
  window.posthog.init(key, {
    api_host: host,
    person_profiles: 'identified_only',
    autocapture: true,
    capture_pageview: true,
    capture_pageleave: true,
    capture_dead_clicks: true,
    capture_performance: { web_vitals: true },
    disable_external_dependency_loading: true
  })
  if (window.posthog.get_distinct_id() !== user) window.posthog.identify(user)
})()
