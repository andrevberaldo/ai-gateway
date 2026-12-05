-- +goose Up
-- Health checks: every service has a health route. Until one is configured
-- and answers 2xx, the service is unavailable and the proxy refuses its calls.
ALTER TABLE services
    ADD COLUMN health_url        text NOT NULL DEFAULT '',
    ADD COLUMN health_status     text NOT NULL DEFAULT 'unavailable'
        CHECK (health_status IN ('available', 'unavailable')),
    ADD COLUMN health_error      text NOT NULL DEFAULT 'no health route configured',
    ADD COLUMN health_failures   int NOT NULL DEFAULT 0,
    ADD COLUMN health_checked_at timestamptz,
    ADD COLUMN health_changed_at timestamptz;

-- Availability now comes from the health checks; the descriptor refresh only
-- records its error in last_error.
UPDATE services SET status = 'active' WHERE status = 'unhealthy';

CREATE TABLE health_checks (
    id          bigserial PRIMARY KEY,
    service_id  uuid NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    ok          boolean NOT NULL,
    status_code int NOT NULL DEFAULT 0,
    latency_ms  int NOT NULL DEFAULT 0,
    error       text NOT NULL DEFAULT '',
    checked_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX health_checks_service_idx ON health_checks (service_id, checked_at DESC);
CREATE INDEX health_checks_checked_idx ON health_checks (checked_at);

-- +goose Down
DROP TABLE health_checks;
ALTER TABLE services
    DROP COLUMN health_changed_at,
    DROP COLUMN health_checked_at,
    DROP COLUMN health_failures,
    DROP COLUMN health_error,
    DROP COLUMN health_status,
    DROP COLUMN health_url;
