-- 0025: kullanıcı (yoksa kaynak adres) bazında tehdit özeti. user küçük harftir.
-- MV bırakılır, tablo logs'tan baştan doldurulur, MV en son yaratılır: dosya yeniden çalıştırılabilir.
DROP VIEW IF EXISTS threat_users_1h_mv;

CREATE TABLE IF NOT EXISTS threat_users_1h (
    hour DateTime('UTC'),
    devid LowCardinality(String),
    vd LowCardinality(String),
    subtype LowCardinality(String),
    action LowCardinality(String),
    severity LowCardinality(String),
    user String,
    srcip IPv6,
    signature String,
    cnt UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (hour, devid, vd, subtype, action, severity, user, srcip, signature)
TTL hour + INTERVAL 730 DAY;

TRUNCATE TABLE threat_users_1h;

INSERT INTO threat_users_1h (hour, devid, vd, subtype, action, severity, user, srcip, signature, cnt)
SELECT toStartOfHour(ts) AS h, devid, vd, subtype, action, severity,
    lowerUTF8(if(user != '', user, extra['unauthuser'])) AS u, srcip,
    multiIf(attack != '', attack, virus != '', virus, app != '', app, hostname) AS g, toUInt64(count())
FROM logs
WHERE type = 'utm' AND ts >= now() - INTERVAL 730 DAY
    AND NOT (subtype IN ('webfilter', 'dns', 'app-ctrl') AND action IN ('passthrough', 'pass', 'monitored', 'accept', 'allowed', 'permit'))
GROUP BY h, devid, vd, subtype, action, severity, u, srcip, g
SETTINGS max_threads = 2, max_memory_usage = 2000000000, max_bytes_before_external_group_by = 500000000;

CREATE MATERIALIZED VIEW IF NOT EXISTS threat_users_1h_mv TO threat_users_1h AS
SELECT hour, devid, vd, subtype, action, severity, u AS user, srcip, g AS signature, toUInt64(count()) AS cnt
FROM (
    SELECT toStartOfHour(ts) AS hour, devid, vd, subtype, action, severity, srcip,
        lowerUTF8(if(user != '', user, extra['unauthuser'])) AS u,
        multiIf(attack != '', attack, virus != '', virus, app != '', app, hostname) AS g
    FROM logs
    WHERE type = 'utm'
        AND NOT (subtype IN ('webfilter', 'dns', 'app-ctrl') AND action IN ('passthrough', 'pass', 'monitored', 'accept', 'allowed', 'permit'))
)
GROUP BY hour, devid, vd, subtype, action, severity, u, srcip, g;
