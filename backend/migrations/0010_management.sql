-- 0010: yönetim özellikleri (Faz 7)
-- device_meta: cihaz başına yönetim bilgisi (not, durum, kaynak). Son yazım kazanır
-- (ReplacingMergeTree, updated_at); okurken FINAL kullanılır.
-- users: panel kullanıcıları. deleted=1 silinmiş (mezar taşı) kullanıcıdır; satır
-- tutulur ki ReplacingMergeTree birleşmesi silmeyi geri almasın.
-- unknown_senders: kabul listesinde olmayan göndericilerin günlük özeti (30 gün).
-- collector_stats.rejected: kabul listesi nedeniyle reddedilen mesaj sayısı.
-- Not: ifadeler noktalı virgül + satır sonu ile bölünür, string/yorum içinde kullanma.

CREATE TABLE IF NOT EXISTS device_meta (
    devid String,
    source_ip IPv6,
    devname String,
    note String,
    status Enum8('active' = 1, 'blocked' = 2),
    origin Enum8('auto' = 1, 'manual' = 2),
    updated_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(updated_at)
ORDER BY devid;

CREATE TABLE IF NOT EXISTS users (
    username String,
    password_hash String,
    role Enum8('yonetici' = 1, 'izleyici' = 2),
    disabled UInt8,
    deleted UInt8,
    created_at DateTime64(3, 'UTC'),
    updated_at DateTime64(3, 'UTC'),
    password_changed_at DateTime64(3, 'UTC'),
    last_login DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(updated_at)
ORDER BY username;

CREATE TABLE IF NOT EXISTS unknown_senders (
    day Date,
    source_ip IPv6,
    devid String,
    devname SimpleAggregateFunction(anyLast, String),
    cnt SimpleAggregateFunction(sum, UInt64),
    first_seen SimpleAggregateFunction(min, DateTime64(3, 'UTC')),
    last_seen SimpleAggregateFunction(max, DateTime64(3, 'UTC')),
    sample SimpleAggregateFunction(anyLast, String)
)
ENGINE = AggregatingMergeTree
ORDER BY (day, source_ip, devid)
TTL day + INTERVAL 30 DAY;

ALTER TABLE collector_stats ADD COLUMN IF NOT EXISTS rejected UInt64 DEFAULT 0;
