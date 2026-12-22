-- anomalies: anomali motorunun bulguları. Son yazım kazanır (ReplacingMergeTree, updated_at), okurken FINAL kullanılır.
-- details dedektöre özgü açıklama alanlarını taşıyan JSON metnidir.
CREATE TABLE IF NOT EXISTS anomalies (
    id String,
    kind LowCardinality(String),
    devid String,
    entity String,
    severity LowCardinality(String),
    status LowCardinality(String),
    score Float64,
    observed Float64,
    expected Float64,
    details String,
    note String,
    updated_by String,
    first_seen DateTime64(3, 'UTC'),
    last_seen DateTime64(3, 'UTC'),
    updated_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(updated_at)
ORDER BY id
TTL toDateTime(last_seen) + INTERVAL 180 DAY;
