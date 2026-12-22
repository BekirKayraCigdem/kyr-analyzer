-- security_list: kullanıcının yönettiği izleme listesi (type=watch) ve anomali istisnaları (type=exception).
-- Son yazım kazanır (ReplacingMergeTree, updated_at), okurken FINAL kullanılır. deleted=1 silinmiş (mezar taşı) satırdır.
CREATE TABLE IF NOT EXISTS security_list (
    id String,
    type LowCardinality(String),
    kind LowCardinality(String),
    devid String,
    value String,
    note String,
    created_by String,
    created_at DateTime64(3, 'UTC'),
    deleted UInt8,
    updated_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(updated_at)
ORDER BY id;
