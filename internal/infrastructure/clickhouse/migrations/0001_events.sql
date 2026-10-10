CREATE TABLE IF NOT EXISTS events (
  event_id UUID, site_id UUID, visitor_hash FixedString(32), session_id UUID,
  name LowCardinality(String), pathname String, entry_page String, referrer String,
  source String, utm_medium String, utm_campaign String,
  country LowCardinality(FixedString(2)), browser LowCardinality(String), os LowCardinality(String), device LowCardinality(String),
  timestamp DateTime64(3, 'UTC')
) ENGINE = ReplacingMergeTree
PARTITION BY toYYYYMM(timestamp)
ORDER BY (site_id, toDate(timestamp), event_id)
TTL toDateTime(timestamp) + INTERVAL 25 MONTH DELETE;
