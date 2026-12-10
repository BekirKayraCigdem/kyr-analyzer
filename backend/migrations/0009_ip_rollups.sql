-- 0009: IP başına özetler (top srcip/dstip)
-- talkers_1h (srcip, dstip) çiftine göre anahtarlandığı için neredeyse logs kadar
-- büyüktür. ips_1h / ips_1d her satırı iki kez sayar: side='src' (srcip) ve
-- side='dst' (dstip). Her tablo iki MV ile beslenir. İfadeler talkers_1h_mv ile
-- aynıdır: type != 'unparsed', cnt = satır, sessions = ara log olmayan satır,
-- sent_bytes/rcvd_bytes = sum(sentdelta)/sum(rcvddelta). ips_1d kovası UTC günüdür.
--
-- Sıra ve backfill: önce MV'ler, sonra backfill. Backfill yalnız o tablonun o
-- tarafı boşken çalışır, böylece dosya yeniden çalıştırıldığında çift sayım
-- olmaz. Üst zaman sınırı yoktur: ts cihazın olay zamanıdır, ekleme zamanı
-- değildir, bu yüzden ts ile MV ve backfill payını ayırmak mümkün değildir.
-- Doğruluk şu varsayıma dayanır: migration sırasında logs'a yazan yoktur.
-- Collector (tek yazar) migration'ları dinleyicileri açmadan önce çalıştırır
-- (cmd/collector/main.go: prepare, srv.Start'tan önce). İstisna: açılışta
-- ClickHouse 60 sn içinde erişilemezse migration arka planda, ingest ile
-- eşzamanlı çalışır. O durumda backfill'den önce MV bir satır yazarsa boşluk
-- koşulu backfill'i atlar (çift sayım değil, eksik geçmiş). Elle onarım:
-- collector durdurulur, TRUNCATE TABLE ips_1h ve ips_1d, ardından
-- schema_migrations'tan '0009_ip_rollups.sql' satırı silinir ve collector
-- başlatılır. Dosya yeniden çalışır, tablolar boş olduğundan backfill yapılır.
-- Not: ifadeler noktalı virgül + satır sonu ile bölünür, string/yorum içinde kullanma.

-- ips_1h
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

INSERT INTO ips_1h (hour, side, devid, vd, action, ip, cnt, sessions, sent_bytes, rcvd_bytes)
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
WHERE type != 'unparsed' AND ts >= now() - INTERVAL 730 DAY
    AND (SELECT count() FROM ips_1h WHERE side = 'src') = 0
GROUP BY hour, devid, vd, action, ip;

INSERT INTO ips_1h (hour, side, devid, vd, action, ip, cnt, sessions, sent_bytes, rcvd_bytes)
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
WHERE type != 'unparsed' AND ts >= now() - INTERVAL 730 DAY
    AND (SELECT count() FROM ips_1h WHERE side = 'dst') = 0
GROUP BY hour, devid, vd, action, ip;

-- ips_1d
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

INSERT INTO ips_1d (day, side, devid, vd, action, ip, cnt, sessions, sent_bytes, rcvd_bytes)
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
WHERE type != 'unparsed' AND ts >= now() - INTERVAL 730 DAY
    AND (SELECT count() FROM ips_1d WHERE side = 'src') = 0
GROUP BY day, devid, vd, action, ip;

INSERT INTO ips_1d (day, side, devid, vd, action, ip, cnt, sessions, sent_bytes, rcvd_bytes)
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
WHERE type != 'unparsed' AND ts >= now() - INTERVAL 730 DAY
    AND (SELECT count() FROM ips_1d WHERE side = 'dst') = 0
GROUP BY day, devid, vd, action, ip;
