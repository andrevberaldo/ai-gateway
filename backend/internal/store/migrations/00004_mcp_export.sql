-- +goose Up
-- A2A agents can also be published as MCP servers: the gateway serves an MCP
-- facade generated from the Agent Card at /s/{ns}/{alias}/mcp. The native A2A
-- route keeps working unchanged.
ALTER TABLE services ADD COLUMN mcp_export boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE services DROP COLUMN mcp_export;
