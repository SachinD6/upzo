-- Recurring maintenance windows and extra notification channel types.

ALTER TABLE maintenance_windows
    ADD COLUMN IF NOT EXISTS recurrence TEXT NOT NULL DEFAULT '';

ALTER TABLE maintenance_windows
    DROP CONSTRAINT IF EXISTS maintenance_windows_recurrence_check;

ALTER TABLE maintenance_windows
    ADD CONSTRAINT maintenance_windows_recurrence_check
    CHECK (recurrence IN ('', 'daily', 'weekly'));

ALTER TABLE notification_channels
    DROP CONSTRAINT IF EXISTS notification_channels_type_check;

ALTER TABLE notification_channels
    ADD CONSTRAINT notification_channels_type_check
    CHECK (type IN ('telegram', 'discord', 'slack', 'webhook', 'email', 'pagerduty', 'opsgenie'));
