-- Add ping and domain monitor types plus heartbeat grace period. Runs after 003_auth.sql.

ALTER TABLE monitors DROP CONSTRAINT IF EXISTS monitors_type_check;
ALTER TABLE monitors
    ADD CONSTRAINT monitors_type_check
    CHECK (type IN ('http', 'tcp', 'dns', 'tls', 'heartbeat', 'ping', 'domain'));

ALTER TABLE monitors
    ADD COLUMN IF NOT EXISTS heartbeat_grace_seconds INT NOT NULL DEFAULT 0;

ALTER TABLE notification_channels
    ALTER COLUMN events SET DEFAULT ARRAY['down', 'recovered', 'degraded', 'tls_expiring', 'domain_expiring'];
