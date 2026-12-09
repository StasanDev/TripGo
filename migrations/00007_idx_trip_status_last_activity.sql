-- +goose Up
-- +goose NO TRANSACTION
CREATE INDEX CONCURRENTLY trip_status_last_activity_idx ON trips (COALESCE(last_position_at, started_at), id) WHERE status = 'active';

-- +goose Down
DROP INDEX CONCURRENTLY trip_status_last_activity_idx;
