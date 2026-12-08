-- 0006: rollup v2 (C1/R13)
-- logs.sentbyte/rcvdbyte oturumun o ana kadarki TOPLAMIDIR. Uzun oturumlarda ara
-- (logid 0000000020) ve kapanis loglari ayni baytlari tekrar tasir, bu yuzden
-- rollup'lar artik satira ait baytlari (sentdelta/rcvddelta) toplar.
-- Rollup kolonlari sent_bytes/rcvd_bytes = kovadaki sum(sentdelta)/sum(rcvddelta).
-- cnt = log satiri, sessions = ara log olmayan satirlar (logid != 0000000020).
-- Not: ifadeler noktali virgul + satir sonu ile bolunur, string/yorum icinde kullanma.

ALTER TABLE logs
    ADD COLUMN IF NOT EXISTS sentdelta UInt64 DEFAULT ifNull(toUInt64OrNull(extra['sentdelta']), sentbyte) CODEC(ZSTD(3)) AFTER rcvdbyte,
    ADD COLUMN IF NOT EXISTS rcvddelta UInt64 DEFAULT ifNull(toUInt64OrNull(extra['rcvddelta']), rcvdbyte) CODEC(ZSTD(3)) AFTER sentdelta,
    ADD COLUMN IF NOT EXISTS trandisp LowCardinality(String) DEFAULT extra['trandisp'] CODEC(ZSTD(3)) AFTER rcvddelta,
    ADD COLUMN IF NOT EXISTS craction UInt32 DEFAULT toUInt32OrZero(extra['craction']) CODEC(ZSTD(3)) AFTER crscore;

DROP VIEW IF EXISTS events_1m_mv SYNC;
DROP VIEW IF EXISTS events_1h_mv SYNC;
DROP VIEW IF EXISTS talkers_1h_mv SYNC;
DROP VIEW IF EXISTS apps_1h_mv SYNC;
DROP VIEW IF EXISTS countries_1h_mv SYNC;
DROP VIEW IF EXISTS threats_1h_mv SYNC;
DROP TABLE IF EXISTS events_1m SYNC;
DROP TABLE IF EXISTS events_1h SYNC;
DROP TABLE IF EXISTS talkers_1h SYNC;
DROP TABLE IF EXISTS apps_1h SYNC;
DROP TABLE IF EXISTS countries_1h SYNC;
DROP TABLE IF EXISTS threats_1h SYNC;

-- events_1m
CREATE TABLE IF NOT EXISTS events_1m (
    minute DateTime('UTC'),
    devid LowCardinality(String),
    vd LowCardinality(String),
    type LowCardinality(String),
    subtype LowCardinality(String),
    action LowCardinality(String),
    level LowCardinality(String),
    cnt UInt64,
    sessions UInt64,
    sent_bytes UInt64,
    rcvd_bytes UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(minute)
ORDER BY (minute, devid, vd, type, subtype, action, level)
TTL minute + INTERVAL 90 DAY;

CREATE MATERIALIZED VIEW IF NOT EXISTS events_1m_mv TO events_1m AS
SELECT
    toStartOfMinute(ts) AS minute,
    devid,
    vd,
    type,
    subtype,
    action,
    level,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed'
GROUP BY minute, devid, vd, type, subtype, action, level;

INSERT INTO events_1m
SELECT
    toStartOfMinute(ts) AS minute,
    devid,
    vd,
    type,
    subtype,
    action,
    level,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed' AND ts >= now() - INTERVAL 90 DAY
GROUP BY minute, devid, vd, type, subtype, action, level;

-- events_1h
CREATE TABLE IF NOT EXISTS events_1h (
    hour DateTime('UTC'),
    devid LowCardinality(String),
    vd LowCardinality(String),
    type LowCardinality(String),
    subtype LowCardinality(String),
    action LowCardinality(String),
    level LowCardinality(String),
    cnt UInt64,
    sessions UInt64,
    sent_bytes UInt64,
    rcvd_bytes UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (hour, devid, vd, type, subtype, action, level)
TTL hour + INTERVAL 730 DAY;

CREATE MATERIALIZED VIEW IF NOT EXISTS events_1h_mv TO events_1h AS
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    vd,
    type,
    subtype,
    action,
    level,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed'
GROUP BY hour, devid, vd, type, subtype, action, level;

INSERT INTO events_1h
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    vd,
    type,
    subtype,
    action,
    level,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed' AND ts >= now() - INTERVAL 730 DAY
GROUP BY hour, devid, vd, type, subtype, action, level;

-- talkers_1h
CREATE TABLE IF NOT EXISTS talkers_1h (
    hour DateTime('UTC'),
    devid LowCardinality(String),
    vd LowCardinality(String),
    action LowCardinality(String),
    srcip IPv6,
    dstip IPv6,
    cnt UInt64,
    sessions UInt64,
    sent_bytes UInt64,
    rcvd_bytes UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (hour, devid, vd, action, srcip, dstip)
TTL hour + INTERVAL 730 DAY;

CREATE MATERIALIZED VIEW IF NOT EXISTS talkers_1h_mv TO talkers_1h AS
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    vd,
    action,
    srcip,
    dstip,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed'
GROUP BY hour, devid, vd, action, srcip, dstip;

INSERT INTO talkers_1h
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    vd,
    action,
    srcip,
    dstip,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed' AND ts >= now() - INTERVAL 730 DAY
GROUP BY hour, devid, vd, action, srcip, dstip;

-- apps_1h
CREATE TABLE IF NOT EXISTS apps_1h (
    hour DateTime('UTC'),
    devid LowCardinality(String),
    vd LowCardinality(String),
    action LowCardinality(String),
    app LowCardinality(String),
    appcat LowCardinality(String),
    cnt UInt64,
    sessions UInt64,
    sent_bytes UInt64,
    rcvd_bytes UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (hour, devid, vd, action, app, appcat)
TTL hour + INTERVAL 730 DAY;

CREATE MATERIALIZED VIEW IF NOT EXISTS apps_1h_mv TO apps_1h AS
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    vd,
    action,
    app,
    appcat,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed'
GROUP BY hour, devid, vd, action, app, appcat;

INSERT INTO apps_1h
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    vd,
    action,
    app,
    appcat,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed' AND ts >= now() - INTERVAL 730 DAY
GROUP BY hour, devid, vd, action, app, appcat;

-- countries_1h
CREATE TABLE IF NOT EXISTS countries_1h (
    hour DateTime('UTC'),
    devid LowCardinality(String),
    vd LowCardinality(String),
    action LowCardinality(String),
    srccountry LowCardinality(String),
    dstcountry LowCardinality(String),
    cnt UInt64,
    sessions UInt64,
    sent_bytes UInt64,
    rcvd_bytes UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (hour, devid, vd, action, srccountry, dstcountry)
TTL hour + INTERVAL 730 DAY;

CREATE MATERIALIZED VIEW IF NOT EXISTS countries_1h_mv TO countries_1h AS
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    vd,
    action,
    srccountry,
    dstcountry,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed'
GROUP BY hour, devid, vd, action, srccountry, dstcountry;

INSERT INTO countries_1h
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    vd,
    action,
    srccountry,
    dstcountry,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed' AND ts >= now() - INTERVAL 730 DAY
GROUP BY hour, devid, vd, action, srccountry, dstcountry;

-- threats_1h
CREATE TABLE IF NOT EXISTS threats_1h (
    hour DateTime('UTC'),
    devid LowCardinality(String),
    vd LowCardinality(String),
    subtype LowCardinality(String),
    signature String,
    severity LowCardinality(String),
    action LowCardinality(String),
    srcip IPv6,
    cnt UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (hour, devid, vd, subtype, signature, severity, action, srcip)
TTL hour + INTERVAL 730 DAY;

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
    toUInt64(count()) AS cnt
FROM logs
WHERE type = 'utm'
GROUP BY hour, devid, vd, subtype, signature, severity, action, srcip;

INSERT INTO threats_1h
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    vd,
    subtype,
    multiIf(attack != '', attack, virus != '', virus, app != '', app, hostname) AS signature,
    severity,
    action,
    srcip,
    toUInt64(count()) AS cnt
FROM logs
WHERE type = 'utm' AND ts >= now() - INTERVAL 730 DAY
GROUP BY hour, devid, vd, subtype, signature, severity, action, srcip;
