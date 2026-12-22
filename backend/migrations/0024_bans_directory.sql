-- 0024: engellenen adresler (FortiGate harici besleme listesi) ve dizin (AD/DNS) kayıtları.
-- bans: son yazım kazanır (updated_at). expires_at = 1970 kalıcı ban, released_at > 1970 elle kaldırılmış demektir.
CREATE TABLE IF NOT EXISTS bans (
    id String,
    ip String,
    scope LowCardinality(String),
    source LowCardinality(String),
    kind LowCardinality(String),
    severity LowCardinality(String),
    devid String,
    note String,
    level UInt8,
    created_by String,
    created_at DateTime64(3, 'UTC'),
    expires_at DateTime64(3, 'UTC'),
    released_by String,
    released_at DateTime64(3, 'UTC'),
    updated_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(updated_at)
ORDER BY id;

-- dir_users: her eşitleme synced_at ile tam bir kopya yazar, okurken en yenisi kullanılır.
CREATE TABLE IF NOT EXISTS dir_users (
    account String,
    name String,
    mail String,
    department String,
    title String,
    disabled UInt8,
    synced_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(synced_at)
ORDER BY (synced_at, account);

-- dir_hosts: adres -> bilgisayar adı (AD bilgisayarı ya da ters DNS). DHCP nedeniyle eskiyen kayıt silinir.
CREATE TABLE IF NOT EXISTS dir_hosts (
    ip String,
    name String,
    os String,
    source LowCardinality(String),
    updated_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(updated_at)
ORDER BY ip
TTL toDateTime(updated_at) + INTERVAL 30 DAY
