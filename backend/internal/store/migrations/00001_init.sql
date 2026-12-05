-- +goose Up
CREATE TABLE users (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email         text NOT NULL UNIQUE,
    handle        text NOT NULL UNIQUE,          -- é o namespace do usuário
    password_hash text NOT NULL,
    role          text NOT NULL CHECK (role IN ('admin', 'user')),
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sessions (
    token_hash text PRIMARY KEY,
    user_id    uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at timestamptz NOT NULL
);

CREATE TABLE registration_tokens (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash    text NOT NULL UNIQUE,
    description   text NOT NULL DEFAULT '',
    owner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    allowed_types text[] NOT NULL DEFAULT ARRAY['a2a', 'mcp', 'rest'],
    auto_approve  boolean NOT NULL DEFAULT false,
    single_use    boolean NOT NULL DEFAULT true,
    expires_at    timestamptz,
    used_at       timestamptz,
    revoked_at    timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- Reserva de nomes: garante que (namespace, alias) é único entre serviços e clientes.
CREATE TABLE names (
    namespace  text NOT NULL,
    alias      text NOT NULL,
    owner_kind text NOT NULL CHECK (owner_kind IN ('service', 'client')),
    owner_id   uuid NOT NULL,
    PRIMARY KEY (namespace, alias)
);

CREATE TABLE services (
    id                    uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    namespace             text NOT NULL,
    alias                 text NOT NULL,
    type                  text NOT NULL CHECK (type IN ('a2a', 'mcp', 'rest')),
    name                  text NOT NULL,
    description           text NOT NULL DEFAULT '',
    base_url              text NOT NULL UNIQUE,
    descriptor_url        text NOT NULL DEFAULT '',
    owner_user_id         uuid NOT NULL REFERENCES users(id),
    status                text NOT NULL CHECK (status IN ('pending', 'active', 'unhealthy', 'disabled')),
    current_descriptor_id uuid,
    last_seen_at          timestamptz,
    last_error            text NOT NULL DEFAULT '',
    created_at            timestamptz NOT NULL DEFAULT now(),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    UNIQUE (namespace, alias)
);

CREATE TABLE service_descriptors (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    service_id       uuid NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    kind             text NOT NULL CHECK (kind IN ('agent_card', 'mcp_discovery', 'openapi')),
    body             jsonb NOT NULL,
    summary          jsonb NOT NULL DEFAULT '{}'::jsonb,
    protocol_version text NOT NULL DEFAULT '',
    hash             text NOT NULL,
    fetched_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON service_descriptors (service_id, fetched_at DESC);

CREATE TABLE clients (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    namespace     text NOT NULL,
    alias         text NOT NULL,
    name          text NOT NULL,
    kind          text NOT NULL CHECK (kind IN ('app', 'user')),
    owner_user_id uuid NOT NULL REFERENCES users(id),
    status        text NOT NULL CHECK (status IN ('active', 'disabled')) DEFAULT 'active',
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (namespace, alias)
);

CREATE TABLE credentials (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_kind  text NOT NULL CHECK (owner_kind IN ('service', 'client')),
    owner_id    uuid NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('inbound_api_key', 'outbound_bearer', 'outbound_header')),
    key_prefix  text,              -- inbound: parte pública da key, usada para busca
    secret_hash text,              -- inbound: sha256 da key
    secret_enc  bytea,             -- outbound: segredo criptografado (AES-GCM)
    header_name text,              -- outbound_header: nome do header
    created_at  timestamptz NOT NULL DEFAULT now(),
    revoked_at  timestamptz
);
CREATE UNIQUE INDEX ON credentials (key_prefix) WHERE key_prefix IS NOT NULL;
CREATE INDEX ON credentials (owner_kind, owner_id);

CREATE TABLE connections (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    consumer_kind     text NOT NULL CHECK (consumer_kind IN ('service', 'client')),
    consumer_id       uuid NOT NULL,
    target_service_id uuid NOT NULL REFERENCES services(id) ON DELETE CASCADE,
    status            text NOT NULL CHECK (status IN ('active', 'inactive')) DEFAULT 'active',
    created_by        uuid REFERENCES users(id),
    created_at        timestamptz NOT NULL DEFAULT now(),
    UNIQUE (consumer_kind, consumer_id, target_service_id),
    CHECK (NOT (consumer_kind = 'service' AND consumer_id = target_service_id))
);

CREATE TABLE call_log (
    id                bigserial PRIMARY KEY,
    connection_id     uuid,
    consumer_kind     text NOT NULL,
    consumer_id       uuid NOT NULL,
    target_service_id uuid NOT NULL,
    protocol          text NOT NULL,
    method            text NOT NULL DEFAULT '',
    task_id           text NOT NULL DEFAULT '',
    status_code       int NOT NULL,
    latency_ms        int NOT NULL,
    error             text NOT NULL DEFAULT '',
    created_at        timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON call_log (created_at DESC);
CREATE INDEX ON call_log (target_service_id, created_at DESC);

-- +goose Down
DROP TABLE call_log;
DROP TABLE connections;
DROP TABLE credentials;
DROP TABLE clients;
DROP TABLE service_descriptors;
DROP TABLE services;
DROP TABLE names;
DROP TABLE registration_tokens;
DROP TABLE sessions;
DROP TABLE users;
