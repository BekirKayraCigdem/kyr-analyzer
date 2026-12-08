CREATE TABLE IF NOT EXISTS devices (
    devid String,
    devname String,
    source_ip IPv6,
    transport LowCardinality(String),
    first_seen DateTime64(3, 'UTC'),
    last_seen DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(last_seen)
ORDER BY devid;
