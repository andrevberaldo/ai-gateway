-- +goose Up
-- Call log details for observability: request and trace ids, time to first
-- byte and payload sizes.
ALTER TABLE call_log
    ADD COLUMN request_id text NOT NULL DEFAULT '',
    ADD COLUMN trace_id   text NOT NULL DEFAULT '',
    ADD COLUMN ttfb_ms    int NOT NULL DEFAULT 0,
    ADD COLUMN bytes_in   bigint NOT NULL DEFAULT 0,
    ADD COLUMN bytes_out  bigint NOT NULL DEFAULT 0;
CREATE INDEX call_log_connection_idx ON call_log (connection_id, created_at DESC);
CREATE INDEX call_log_consumer_idx ON call_log (consumer_id, created_at DESC);
CREATE INDEX call_log_trace_idx ON call_log (trace_id) WHERE trace_id <> '';

-- +goose Down
DROP INDEX call_log_trace_idx;
DROP INDEX call_log_consumer_idx;
DROP INDEX call_log_connection_idx;
ALTER TABLE call_log
    DROP COLUMN bytes_out,
    DROP COLUMN bytes_in,
    DROP COLUMN ttfb_ms,
    DROP COLUMN trace_id,
    DROP COLUMN request_id;
