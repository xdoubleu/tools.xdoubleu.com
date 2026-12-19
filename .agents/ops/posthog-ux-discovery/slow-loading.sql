-- Slowest routes and image sources from the web app's own events
-- (web/lib/uxTiming.ts). Image events are sampled 50% and capped per page
-- visit, so compare rates between runs, not absolute counts.
SELECT event, properties.route AS route, properties.source AS source,
  properties.$device_type AS device_type, count() AS events, uniq(person_id) AS users,
  quantile(0.75)(toFloat(properties.duration_ms)) AS p75_ms
FROM events
WHERE event IN ('image_slow', 'image_failed', 'screen_slow')
  AND timestamp > now() - INTERVAL 14 DAY
GROUP BY event, route, source, device_type
ORDER BY events DESC
