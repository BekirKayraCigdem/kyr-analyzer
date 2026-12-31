-- 0038: yerel ağdan internete gönderilen verinin günlük özeti (veri sızıntısı sayfası ve uyarıları).
-- 64 KB'tan az gönderen oturumların hedefi tutulmaz (dst = ::): toplam doğru kalır, satır sayısı sayfa gezmeleriyle şişmez.
-- port 10000'den büyükse 0 yazılır. Kurum ve ülke GeoIP'ten okurken bulunur.
-- MV bırakılır, tablo logs'tan baştan doldurulur, MV en son yaratılır: dosya yeniden çalıştırılabilir.
DROP VIEW IF EXISTS uploads_1d_mv;

CREATE TABLE IF NOT EXISTS uploads_1d (
    day Date,
    devid LowCardinality(String),
    src IPv6,
    dst IPv6,
    app LowCardinality(String),
    appcat LowCardinality(String),
    port UInt16,
    sent SimpleAggregateFunction(sum, UInt64),
    rcvd SimpleAggregateFunction(sum, UInt64),
    sessions SimpleAggregateFunction(sum, UInt64),
    first SimpleAggregateFunction(min, DateTime('UTC')),
    last SimpleAggregateFunction(max, DateTime('UTC')),
    users SimpleAggregateFunction(groupUniqArrayArray(5), Array(String))
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (src, day, devid, dst, app, appcat, port)
TTL day + INTERVAL 730 DAY;

TRUNCATE TABLE uploads_1d;

INSERT INTO uploads_1d (day, devid, src, dst, app, appcat, port, sent, rcvd, sessions, first, last, users)
SELECT toDate(ts) AS day, devid, srcip AS src, if(sentbyte >= 65536, dstip, toIPv6('::')) AS dst, app, appcat, if(dstport <= 10000, dstport, 0) AS port,
    toUInt64(sum(sentdelta)) AS sent, toUInt64(sum(rcvddelta)) AS rcvd, toUInt64(countIf(logid != '0000000020')) AS sessions,
    toDateTime(min(ts), 'UTC') AS first, toDateTime(max(ts), 'UTC') AS last, groupUniqArrayIf(5)(user, user != '') AS users
FROM logs
WHERE type = 'traffic' AND subtype = 'forward' AND sentdelta > 0 AND action NOT IN ('deny','block','blocked','drop','dropped','reset','reject')
    AND ((srcip >= toIPv6('::ffff:10.0.0.0') AND srcip <= toIPv6('::ffff:10.255.255.255')) OR (srcip >= toIPv6('::ffff:172.16.0.0') AND srcip <= toIPv6('::ffff:172.31.255.255')) OR (srcip >= toIPv6('::ffff:192.168.0.0') AND srcip <= toIPv6('::ffff:192.168.255.255')) OR (srcip >= toIPv6('fc00::') AND srcip <= toIPv6('fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff')))
    AND NOT (((dstip >= toIPv6('::ffff:10.0.0.0') AND dstip <= toIPv6('::ffff:10.255.255.255')) OR (dstip >= toIPv6('::ffff:172.16.0.0') AND dstip <= toIPv6('::ffff:172.31.255.255')) OR (dstip >= toIPv6('::ffff:192.168.0.0') AND dstip <= toIPv6('::ffff:192.168.255.255')) OR (dstip >= toIPv6('fc00::') AND dstip <= toIPv6('fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff'))) OR (dstip >= toIPv6('::') AND dstip <= toIPv6('::1')) OR (dstip >= toIPv6('::ffff:0.0.0.0') AND dstip <= toIPv6('::ffff:0.255.255.255')) OR (dstip >= toIPv6('::ffff:100.64.0.0') AND dstip <= toIPv6('::ffff:100.127.255.255')) OR (dstip >= toIPv6('::ffff:127.0.0.0') AND dstip <= toIPv6('::ffff:127.255.255.255')) OR (dstip >= toIPv6('::ffff:169.254.0.0') AND dstip <= toIPv6('::ffff:169.254.255.255')) OR (dstip >= toIPv6('::ffff:224.0.0.0') AND dstip <= toIPv6('::ffff:255.255.255.255')) OR dstip >= toIPv6('fe80::')) AND ts >= now() - INTERVAL 730 DAY
GROUP BY day, devid, src, dst, app, appcat, port
SETTINGS max_threads = 2, max_memory_usage = 2000000000, max_bytes_before_external_group_by = 500000000;

CREATE MATERIALIZED VIEW IF NOT EXISTS uploads_1d_mv TO uploads_1d AS
SELECT toDate(ts) AS day, devid, srcip AS src, if(sentbyte >= 65536, dstip, toIPv6('::')) AS dst, app, appcat, if(dstport <= 10000, dstport, 0) AS port,
    toUInt64(sum(sentdelta)) AS sent, toUInt64(sum(rcvddelta)) AS rcvd, toUInt64(countIf(logid != '0000000020')) AS sessions,
    toDateTime(min(ts), 'UTC') AS first, toDateTime(max(ts), 'UTC') AS last, groupUniqArrayIf(5)(user, user != '') AS users
FROM logs
WHERE type = 'traffic' AND subtype = 'forward' AND sentdelta > 0 AND action NOT IN ('deny','block','blocked','drop','dropped','reset','reject')
    AND ((srcip >= toIPv6('::ffff:10.0.0.0') AND srcip <= toIPv6('::ffff:10.255.255.255')) OR (srcip >= toIPv6('::ffff:172.16.0.0') AND srcip <= toIPv6('::ffff:172.31.255.255')) OR (srcip >= toIPv6('::ffff:192.168.0.0') AND srcip <= toIPv6('::ffff:192.168.255.255')) OR (srcip >= toIPv6('fc00::') AND srcip <= toIPv6('fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff')))
    AND NOT (((dstip >= toIPv6('::ffff:10.0.0.0') AND dstip <= toIPv6('::ffff:10.255.255.255')) OR (dstip >= toIPv6('::ffff:172.16.0.0') AND dstip <= toIPv6('::ffff:172.31.255.255')) OR (dstip >= toIPv6('::ffff:192.168.0.0') AND dstip <= toIPv6('::ffff:192.168.255.255')) OR (dstip >= toIPv6('fc00::') AND dstip <= toIPv6('fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff'))) OR (dstip >= toIPv6('::') AND dstip <= toIPv6('::1')) OR (dstip >= toIPv6('::ffff:0.0.0.0') AND dstip <= toIPv6('::ffff:0.255.255.255')) OR (dstip >= toIPv6('::ffff:100.64.0.0') AND dstip <= toIPv6('::ffff:100.127.255.255')) OR (dstip >= toIPv6('::ffff:127.0.0.0') AND dstip <= toIPv6('::ffff:127.255.255.255')) OR (dstip >= toIPv6('::ffff:169.254.0.0') AND dstip <= toIPv6('::ffff:169.254.255.255')) OR (dstip >= toIPv6('::ffff:224.0.0.0') AND dstip <= toIPv6('::ffff:255.255.255.255')) OR dstip >= toIPv6('fe80::'))
GROUP BY day, devid, src, dst, app, appcat, port
