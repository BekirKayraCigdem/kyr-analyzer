-- user_prefs: kullanıcı başına tercihler (anahtar/değer, örn. Genel Bakış widget düzeni).
-- Son yazım kazanır (ReplacingMergeTree, updated_at), okurken FINAL kullanılır.
-- deleted=1 silinmiş (mezar taşı) satırdır, satır tutulur ki birleşme silmeyi geri almasın.

CREATE TABLE IF NOT EXISTS user_prefs (
    username String,
    key LowCardinality(String),
    value String,
    deleted UInt8,
    updated_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(updated_at)
ORDER BY (username, key);
