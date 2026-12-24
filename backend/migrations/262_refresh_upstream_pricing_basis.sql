-- Force one fresh catalog fetch after switching managed cards to supplier
-- standard unit prices. Failed fetches keep the last good catalog.
UPDATE upstream_channel_pricing
SET last_attempt = NULL,
    failed = FALSE
WHERE id = 1 AND enabled;
