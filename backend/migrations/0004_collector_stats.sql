CREATE TABLE IF NOT EXISTS collector_stats (
    ts DateTime('UTC'),
    host LowCardinality(String),
    received UInt64,
    parsed UInt64,
    parse_errors UInt64,
    truncated UInt64,
    written UInt64,
    spooled UInt64,
    spool_replayed UInt64,
    dropped UInt64,
    udp_kernel_drops UInt64
)
ENGINE = MergeTree
ORDER BY ts
TTL ts + INTERVAL 30 DAY;
