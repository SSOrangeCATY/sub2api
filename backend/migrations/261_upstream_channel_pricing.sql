-- Only channels with this immutable supplier ID are owned by the sync job.
-- Channel names are display text and never confer ownership.
ALTER TABLE channels ADD COLUMN IF NOT EXISTS upstream_plaza_id BIGINT
    CHECK (upstream_plaza_id > 0);
CREATE UNIQUE INDEX IF NOT EXISTS idx_channels_upstream_plaza_id
    ON channels(upstream_plaza_id) WHERE upstream_plaza_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS upstream_channel_pricing (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    enabled BOOLEAN NOT NULL DEFAULT false,
    version BIGINT NOT NULL DEFAULT 1,
    mappings JSONB NOT NULL DEFAULT '{}',
    catalog JSONB NOT NULL DEFAULT '[]',
    last_attempt TIMESTAMPTZ,
    last_success TIMESTAMPTZ,
    failed BOOLEAN NOT NULL DEFAULT false,
    monitor_scope JSONB NOT NULL DEFAULT '[]'
);
INSERT INTO upstream_channel_pricing (id) VALUES (1) ON CONFLICT DO NOTHING;
