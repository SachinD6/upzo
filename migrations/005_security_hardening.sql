-- Security hardening: TOTP replay protection, pending login attempt cap, and non-negative heartbeat grace check.
-- Runs after 004_monitor_ping_domain_heartbeat_grace.sql.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS totp_last_step BIGINT NOT NULL DEFAULT 0;

ALTER TABLE two_fa_pending_logins
    ADD COLUMN IF NOT EXISTS attempts INT NOT NULL DEFAULT 0;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'monitors_heartbeat_grace_nonneg'
    ) THEN
        ALTER TABLE monitors
            ADD CONSTRAINT monitors_heartbeat_grace_nonneg
            CHECK (heartbeat_grace_seconds >= 0);
    END IF;
END $$;
