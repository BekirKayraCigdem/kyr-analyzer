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
    sentbyte UInt64,
    rcvdbyte UInt64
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
    toUInt64(sum(sentbyte)) AS sentbyte,
    toUInt64(sum(rcvdbyte)) AS rcvdbyte
FROM logs
WHERE type != 'unparsed'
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
    sentbyte UInt64,
    rcvdbyte UInt64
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
    toUInt64(sum(sentbyte)) AS sentbyte,
    toUInt64(sum(rcvdbyte)) AS rcvdbyte
FROM logs
WHERE type != 'unparsed'
GROUP BY hour, devid, vd, type, subtype, action, level;

-- talkers_1h
CREATE TABLE IF NOT EXISTS talkers_1h (
    hour DateTime('UTC'),
    devid LowCardinality(String),
    srcip IPv6,
    dstip IPv6,
    cnt UInt64,
    sentbyte UInt64,
    rcvdbyte UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (hour, devid, srcip, dstip)
TTL hour + INTERVAL 730 DAY;

CREATE MATERIALIZED VIEW IF NOT EXISTS talkers_1h_mv TO talkers_1h AS
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    srcip,
    dstip,
    toUInt64(count()) AS cnt,
    toUInt64(sum(sentbyte)) AS sentbyte,
    toUInt64(sum(rcvdbyte)) AS rcvdbyte
FROM logs
WHERE type != 'unparsed'
GROUP BY hour, devid, srcip, dstip;

-- apps_1h
CREATE TABLE IF NOT EXISTS apps_1h (
    hour DateTime('UTC'),
    devid LowCardinality(String),
    app LowCardinality(String),
    appcat LowCardinality(String),
    cnt UInt64,
    sentbyte UInt64,
    rcvdbyte UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (hour, devid, app, appcat)
TTL hour + INTERVAL 730 DAY;

CREATE MATERIALIZED VIEW IF NOT EXISTS apps_1h_mv TO apps_1h AS
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    app,
    appcat,
    toUInt64(count()) AS cnt,
    toUInt64(sum(sentbyte)) AS sentbyte,
    toUInt64(sum(rcvdbyte)) AS rcvdbyte
FROM logs
WHERE type != 'unparsed'
GROUP BY hour, devid, app, appcat;

-- countries_1h
CREATE TABLE IF NOT EXISTS countries_1h (
    hour DateTime('UTC'),
    devid LowCardinality(String),
    srccountry LowCardinality(String),
    dstcountry LowCardinality(String),
    cnt UInt64,
    sentbyte UInt64,
    rcvdbyte UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (hour, devid, srccountry, dstcountry)
TTL hour + INTERVAL 730 DAY;

CREATE MATERIALIZED VIEW IF NOT EXISTS countries_1h_mv TO countries_1h AS
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    srccountry,
    dstcountry,
    toUInt64(count()) AS cnt,
    toUInt64(sum(sentbyte)) AS sentbyte,
    toUInt64(sum(rcvdbyte)) AS rcvdbyte
FROM logs
WHERE type != 'unparsed'
GROUP BY hour, devid, srccountry, dstcountry;

-- threats_1h
CREATE TABLE IF NOT EXISTS threats_1h (
    hour DateTime('UTC'),
    devid LowCardinality(String),
    subtype LowCardinality(String),
    signature String,
    severity LowCardinality(String),
    action LowCardinality(String),
    srcip IPv6,
    cnt UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (hour, devid, subtype, signature, severity, action, srcip)
TTL hour + INTERVAL 730 DAY;

CREATE MATERIALIZED VIEW IF NOT EXISTS threats_1h_mv TO threats_1h AS
SELECT
    toStartOfHour(ts) AS hour,
    devid,
    subtype,
    multiIf(attack != '', attack, virus != '', virus, app != '', app, hostname) AS signature,
    severity,
    action,
    srcip,
    toUInt64(count()) AS cnt
FROM logs
WHERE type = 'utm'
GROUP BY hour, devid, subtype, signature, severity, action, srcip;
