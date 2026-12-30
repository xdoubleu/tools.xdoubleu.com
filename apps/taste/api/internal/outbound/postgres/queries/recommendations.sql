-- name: ListRecommendations :many
SELECT
r.id,
r.domain,
r.track,
r.title,
r.creator,
r.year,
    r.catalog_ref,
r.url,
r.image_url,
r.why,
r.sources,
r.score,
    r.generated_at,
r.feedback,
r.saved,
r.accepted,
r.on_my_services
FROM taste.recommendations AS r
WHERE r.user_id = $1 AND ($2::text = '' OR r.domain = $2::text)
  AND ($3::text = '' OR r.track = $3::text)
  AND r.feedback <> 'seen'
  AND CASE WHEN $4::bool THEN r.saved ELSE r.generated_at = (
      SELECT p.recommended_at
      FROM taste.profiles AS p
      WHERE p.user_id = r.user_id
  ) END
ORDER BY r.score DESC, r.title ASC;

-- name: TouchedRecommendations :many
SELECT
id,
domain,
track,
title,
catalog_ref,
feedback
FROM taste.recommendations
WHERE user_id = $1 AND (feedback <> '' OR saved OR accepted)
ORDER BY feedback_at DESC NULLS LAST, generated_at DESC;

-- name: GetRecommendation :one
SELECT
id,
domain,
track,
title,
creator,
year,
    catalog_ref,
url,
image_url,
why,
sources,
score,
generated_at,
feedback,
    saved,
accepted,
on_my_services
FROM taste.recommendations
WHERE user_id = $1 AND id = $2;

-- name: SetRecommendationFeedback :one
UPDATE taste.recommendations SET feedback = $3, feedback_at = $4
WHERE user_id = $1 AND id = $2
RETURNING id, domain, track, title, creator, year,
    catalog_ref, url, image_url, why, sources, score, generated_at, feedback,
    saved, accepted, on_my_services;

-- name: SetRecommendationSaved :one
UPDATE taste.recommendations SET saved = $3
WHERE user_id = $1 AND id = $2
RETURNING id, domain, track, title, creator, year,
    catalog_ref, url, image_url, why, sources, score, generated_at, feedback,
    saved, accepted, on_my_services;

-- name: SetRecommendationAccepted :one
UPDATE taste.recommendations SET accepted = TRUE
WHERE user_id = $1 AND id = $2
RETURNING id, domain, track, title, creator, year,
    catalog_ref, url, image_url, why, sources, score, generated_at, feedback,
    saved, accepted, on_my_services;

-- name: SetRecommendationSeen :one
UPDATE taste.recommendations SET feedback = 'seen', feedback_at = $3
WHERE user_id = $1 AND id = $2
RETURNING id, domain, track, title, creator, year,
    catalog_ref, url, image_url, why, sources, score, generated_at, feedback,
    saved, accepted, on_my_services;

-- name: HitRates :many
SELECT
domain,
track,
    COUNT(*) FILTER (WHERE feedback = 'hit') AS hits,
    COUNT(*) FILTER (WHERE feedback = 'miss') AS misses
FROM taste.recommendations
WHERE user_id = $1 AND feedback IN ('hit', 'miss')
GROUP BY domain, track;

-- name: DeleteUntouchedRecommendations :exec
DELETE FROM taste.recommendations
WHERE user_id = $1 AND NOT (feedback <> '' OR saved OR accepted);

-- name: InsertRecommendation :exec
INSERT INTO taste.recommendations
    (user_id, domain, track, title, creator, year, catalog_ref, url,
     image_url, why, sources, score, generated_at, on_my_services)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14);

-- name: SaveRecommendationsRun :exec
INSERT INTO taste.profiles (user_id, recommended_at) VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE
SET recommended_at = $2, recommendations_attempted_at = $2,
    recommendations_error = '';

-- name: SaveRecommendationsError :exec
UPDATE taste.profiles
SET recommendations_error = $2, recommendations_attempted_at = $3
WHERE user_id = $1;

-- name: RequestRecommendations :execrows
UPDATE taste.profiles SET recommendations_requested_at = $2
WHERE user_id = $1 AND generated_at IS NOT NULL
  AND (recommendations_requested_at IS NULL
       OR recommendations_requested_at < $3);

-- name: DueRecommendations :many
SELECT user_id FROM taste.profiles
WHERE user_id = ANY($1::text[]) AND generated_at IS NOT NULL
  AND ((recommendations_requested_at IS NOT NULL
        AND (recommendations_attempted_at IS NULL
             OR recommendations_attempted_at < recommendations_requested_at))
       OR ((recommended_at IS NULL OR recommended_at < generated_at)
           AND (recommendations_attempted_at IS NULL
                OR recommendations_attempted_at < generated_at
                OR recommendations_attempted_at < $2)))
ORDER BY user_id;

-- name: RecommendationsStatus :one
SELECT
recommended_at,
recommendations_error,
    recommendations_requested_at,
    COALESCE(generated_at IS NOT NULL
    AND (recommendations_requested_at IS NOT NULL
     AND (recommendations_attempted_at IS NULL
          OR recommendations_attempted_at < recommendations_requested_at)),
          FALSE
          )::boolean AS pending
FROM taste.profiles
WHERE user_id = $1;
