-- audit_log: panelde kim, ne zaman, nereden, ne yaptı. Satırlar güncellenmez ve silinmez, 2 yıl sonra düşer.
-- ReplacingMergeTree yalnız yarım kalan yazmanın yinelenmesinden doğan çift satırları eler (aynı at + id).
CREATE TABLE IF NOT EXISTS audit_log (
    at DateTime64(3, 'UTC'),
    id String,
    username String,
    ip String,
    action LowCardinality(String),
    target String,
    result LowCardinality(String),
    changes String
)
ENGINE = ReplacingMergeTree
ORDER BY (at, id)
TTL toDateTime(at) + INTERVAL 730 DAY;
