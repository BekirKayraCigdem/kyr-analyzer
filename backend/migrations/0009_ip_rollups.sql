-- 0009: IP başına özetler (top srcip/dstip)
-- talkers_1h (srcip, dstip) çiftine göre anahtarlandığı için neredeyse logs kadar
-- büyüktür. ips_1h / ips_1d her satırı iki kez sayar: side='src' (srcip) ve
-- side='dst' (dstip). Her tablo iki MV ile beslenir. İfadeler talkers_1h_mv ile
-- aynıdır: type != 'unparsed', cnt = satır, sessions = ara log olmayan satır,
-- sent_bytes/rcvd_bytes = sum(sentdelta)/sum(rcvddelta). ips_1d kovası UTC günüdür.
--
-- 0007 deseni: MV'ler bırakılır, _new ara tabloları logs'tan baştan doldurulur
-- (logs tek geçişte okunur, ARRAY JOIN iki tarafı üretir), ips_1d_new ips_1h_new'den
-- türetilir (UTC gün = saatlerin toplamı, logs ikinci kez okunmaz), tablolar takas
-- edilir ve MV'ler en son yaratılır. Dosyanın her çalışması tabloları baştan
-- kurar: kısmi bir hatadan sonra tekrar çalışınca eksik veya çift sayım kalmaz.
-- Kabul edilen boşluk (0007 ile aynı): backfill ile MV yaratılması arasında logs'a
-- yazılan satırlar özette olmayabilir. Normal açılışta bu olmaz: collector
-- migration'ı dinleyicileri açmadan önce çalıştırır (cmd/collector/main.go).
-- Bellek: GROUP BY 500 MB'tan sonra diske taşar, sorgu 2 GB ile sınırlıdır
-- (sunucu RAM'in %50'si ile sınırlı, bkz. deploy/clickhouse/config.d/kyr.xml).
-- Not: ifadeler noktalı virgül + satır sonu ile bölünür, string/yorum içinde kullanma.

DROP VIEW IF EXISTS ips_1h_src_mv;

DROP VIEW IF EXISTS ips_1h_dst_mv;

DROP VIEW IF EXISTS ips_1d_src_mv;

DROP VIEW IF EXISTS ips_1d_dst_mv;

CREATE TABLE IF NOT EXISTS ips_1h (
    hour DateTime('UTC'),
    side Enum8('src' = 1, 'dst' = 2),
    devid LowCardinality(String),
    vd LowCardinality(String),
    action LowCardinality(String),
    ip IPv6,
    cnt UInt64,
    sessions UInt64,
    sent_bytes UInt64,
    rcvd_bytes UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (side, hour, devid, vd, action, ip)
TTL hour + INTERVAL 730 DAY;

CREATE TABLE IF NOT EXISTS ips_1d (
    day Date,
    side Enum8('src' = 1, 'dst' = 2),
    devid LowCardinality(String),
    vd LowCardinality(String),
    action LowCardinality(String),
    ip IPv6,
    cnt UInt64,
    sessions UInt64,
    sent_bytes UInt64,
    rcvd_bytes UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (side, day, devid, vd, action, ip)
TTL day + INTERVAL 730 DAY;

DROP TABLE IF EXISTS ips_1h_new;

DROP TABLE IF EXISTS ips_1d_new;

CREATE TABLE ips_1h_new (
    hour DateTime('UTC'),
    side Enum8('src' = 1, 'dst' = 2),
    devid LowCardinality(String),
    vd LowCardinality(String),
    action LowCardinality(String),
    ip IPv6,
    cnt UInt64,
    sessions UInt64,
    sent_bytes UInt64,
    rcvd_bytes UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (side, hour, devid, vd, action, ip)
TTL hour + INTERVAL 730 DAY;

CREATE TABLE ips_1d_new (
    day Date,
    side Enum8('src' = 1, 'dst' = 2),
    devid LowCardinality(String),
    vd LowCardinality(String),
    action LowCardinality(String),
    ip IPv6,
    cnt UInt64,
    sessions UInt64,
    sent_bytes UInt64,
    rcvd_bytes UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (side, day, devid, vd, action, ip)
TTL day + INTERVAL 730 DAY;

INSERT INTO ips_1h_new (hour, side, devid, vd, action, ip, cnt, sessions, sent_bytes, rcvd_bytes)
SELECT
    toStartOfHour(ts) AS hour,
    s.1 AS side,
    devid,
    vd,
    action,
    s.2 AS ip,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
ARRAY JOIN [('src', srcip), ('dst', dstip)] AS s
WHERE type != 'unparsed' AND ts >= now() - INTERVAL 730 DAY
GROUP BY hour, side, devid, vd, action, ip
SETTINGS max_threads = 2, max_memory_usage = 2000000000, max_bytes_before_external_group_by = 500000000;

INSERT INTO ips_1d_new (day, side, devid, vd, action, ip, cnt, sessions, sent_bytes, rcvd_bytes)
SELECT
    toDate(hour) AS day,
    side,
    devid,
    vd,
    action,
    ip,
    sum(cnt) AS cnt,
    sum(sessions) AS sessions,
    sum(sent_bytes) AS sent_bytes,
    sum(rcvd_bytes) AS rcvd_bytes
FROM ips_1h_new
GROUP BY day, side, devid, vd, action, ip
SETTINGS max_threads = 2, max_memory_usage = 2000000000, max_bytes_before_external_group_by = 500000000;

EXCHANGE TABLES ips_1h AND ips_1h_new;

EXCHANGE TABLES ips_1d AND ips_1d_new;

DROP TABLE IF EXISTS ips_1h_new;

DROP TABLE IF EXISTS ips_1d_new;

CREATE MATERIALIZED VIEW IF NOT EXISTS ips_1h_src_mv TO ips_1h AS
SELECT
    toStartOfHour(ts) AS hour,
    'src' AS side,
    devid,
    vd,
    action,
    srcip AS ip,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed'
GROUP BY hour, devid, vd, action, ip;

CREATE MATERIALIZED VIEW IF NOT EXISTS ips_1h_dst_mv TO ips_1h AS
SELECT
    toStartOfHour(ts) AS hour,
    'dst' AS side,
    devid,
    vd,
    action,
    dstip AS ip,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed'
GROUP BY hour, devid, vd, action, ip;

CREATE MATERIALIZED VIEW IF NOT EXISTS ips_1d_src_mv TO ips_1d AS
SELECT
    toDate(ts) AS day,
    'src' AS side,
    devid,
    vd,
    action,
    srcip AS ip,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed'
GROUP BY day, devid, vd, action, ip;

CREATE MATERIALIZED VIEW IF NOT EXISTS ips_1d_dst_mv TO ips_1d AS
SELECT
    toDate(ts) AS day,
    'dst' AS side,
    devid,
    vd,
    action,
    dstip AS ip,
    toUInt64(count()) AS cnt,
    toUInt64(countIf(logid != '0000000020')) AS sessions,
    toUInt64(sum(sentdelta)) AS sent_bytes,
    toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM logs
WHERE type != 'unparsed'
GROUP BY day, devid, vd, action, ip;
