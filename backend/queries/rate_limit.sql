-- name: AcquireRequestLimit :one
INSERT INTO request_rate_limits (scope, subject, window_start, request_count)
VALUES (sqlc.arg(scope), sqlc.arg(subject), date_trunc('minute', statement_timestamp()), 1)
ON CONFLICT (scope, subject, window_start) DO UPDATE
SET request_count = request_rate_limits.request_count + 1
WHERE request_rate_limits.request_count < sqlc.arg(max_requests)::int
RETURNING request_count;

-- name: CleanupRequestLimits :exec
DELETE FROM request_rate_limits WHERE window_start < statement_timestamp() - interval '1 hour';
