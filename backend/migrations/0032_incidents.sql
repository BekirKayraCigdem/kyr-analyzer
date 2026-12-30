-- incidents: aynı adres ya da kullanıcıyla ilgili anomalilerin toplandığı olaylar. Son yazım kazanır
-- (ReplacingMergeTree, updated_at), okurken FINAL kullanılır. history işlem geçmişinin JSON dizisidir.
CREATE TABLE IF NOT EXISTS incidents (
    id String,
    number UInt32,
    subject String,
    severity LowCardinality(String),
    status LowCardinality(String),
    resolution LowCardinality(String),
    assignee String,
    kinds Array(String),
    devids Array(String),
    actors Array(String),
    victims Array(String),
    anomalies Array(String),
    history String,
    first_seen DateTime64(3, 'UTC'),
    last_seen DateTime64(3, 'UTC'),
    updated_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(updated_at)
ORDER BY id
TTL toDateTime(last_seen) + INTERVAL 180 DAY;
