-- threats_1h'e dstip (hedef IP) boyutu ekler. SummingMergeTree ORDER BY'ı
-- değiştirilemediğinden tablo yeniden kurulur: MV bırakılır, yeni tablo ham
-- logs'tan doldurulur, tablolar takas edilir, MV dstip ile yeniden yaratılır.
-- Tüm ifadeler yeniden çalıştırılabilir. Not: MV bırakılıp yeniden
-- kurulana kadar gelen utm satırları özetten kaçabilir (backfill süresi boyunca).

DROP VIEW IF EXISTS threats_1h_mv;

DROP TABLE IF EXISTS threats_1h_v2;

CREATE TABLE threats_1h_v2 (
    hour DateTime('UTC'),
    devid LowCardinality(String),
    vd LowCardinality(String),
    subtype LowCardinality(String),
    signature String,
    severity LowCardinality(String),
    action LowCardinality(String),
    srcip IPv6,
    dstip IPv6,
    cnt UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (hour, devid, vd, subtype, signature, severity, action, srcip, dstip)
TTL hour + INTERVAL 730 DAY;

INSERT INTO threats_1h_v2
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    vd,
    subtype,
    multiIf(attack != '', attack, virus != '', virus, app != '', app, hostname) AS signature,
    severity,
    action,
    srcip,
    dstip,
    toUInt64(count()) AS cnt
FROM logs
WHERE type = 'utm' AND ts >= now() - INTERVAL 730 DAY
GROUP BY hour, devid, vd, subtype, signature, severity, action, srcip, dstip;

EXCHANGE TABLES threats_1h AND threats_1h_v2;

DROP TABLE IF EXISTS threats_1h_v2;

CREATE MATERIALIZED VIEW IF NOT EXISTS threats_1h_mv TO threats_1h AS
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    vd,
    subtype,
    multiIf(attack != '', attack, virus != '', virus, app != '', app, hostname) AS signature,
    severity,
    action,
    srcip,
    dstip,
    toUInt64(count()) AS cnt
FROM logs
WHERE type = 'utm'
GROUP BY hour, devid, vd, subtype, signature, severity, action, srcip, dstip;
