-- +goose Up
CREATE TABLE request_rate_limits (
    scope text NOT NULL CHECK (scope IN ('oauth_start', 'branch_create', 'invitation_create')),
    subject uuid NOT NULL,
    window_start timestamptz NOT NULL,
    request_count integer NOT NULL CHECK (request_count > 0),
    PRIMARY KEY (scope, subject, window_start)
);
CREATE INDEX request_rate_limits_window_idx ON request_rate_limits(window_start);
ALTER TABLE ai_requests ADD COLUMN retry_after timestamptz;
CREATE INDEX ai_requests_global_date_idx ON ai_requests(quota_date);
CREATE INDEX ai_requests_actor_started_idx ON ai_requests(actor_id, started_at);
CREATE INDEX ai_requests_active_started_idx ON ai_requests(started_at) WHERE status IN ('reserved', 'unknown');
CREATE INDEX ai_requests_retry_after_idx ON ai_requests(retry_after) WHERE retry_after IS NOT NULL;

-- +goose Down
DROP INDEX ai_requests_retry_after_idx;
DROP INDEX ai_requests_active_started_idx;
DROP INDEX ai_requests_actor_started_idx;
DROP INDEX ai_requests_global_date_idx;
ALTER TABLE ai_requests DROP COLUMN retry_after;
DROP TABLE request_rate_limits;
