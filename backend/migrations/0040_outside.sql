-- 0040: internetten gelen adreslerin günlük özeti (saldırganlar sayfası).
-- denied: engellenen TCP/UDP bağlantısı. Web, DNS ve benzeri sunuculardan yüksek porta gelen engellenmiş paket
-- geç kalmış yanıttır, sayılmaz. answered: karşılık alınan oturum (TCP'de 200 baytın üstü). taken: adresin aldığı bayt.
-- attacks: IPS, virüs, WAF ve DoS kayıtları. ports/dsts engellenen denemelerin portu ve hedefidir, günde en çok 100.
-- MV bırakılır, tablo logs'tan baştan doldurulur, MV en son yaratılır: dosya yeniden çalıştırılabilir.
DROP VIEW IF EXISTS outside_1d_mv;

CREATE TABLE IF NOT EXISTS outside_1d (
    day Date,
    devid LowCardinality(String),
    src IPv6,
    first SimpleAggregateFunction(min, DateTime('UTC')),
    last SimpleAggregateFunction(max, DateTime('UTC')),
    denied SimpleAggregateFunction(sum, UInt64),
    sessions SimpleAggregateFunction(sum, UInt64),
    answered SimpleAggregateFunction(sum, UInt64),
    taken SimpleAggregateFunction(sum, UInt64),
    attacks SimpleAggregateFunction(sum, UInt64),
    attacks_passed SimpleAggregateFunction(sum, UInt64),
    ports SimpleAggregateFunction(groupUniqArrayArray(100), Array(UInt16)),
    dsts SimpleAggregateFunction(groupUniqArrayArray(100), Array(IPv6)),
    open_ports SimpleAggregateFunction(groupUniqArrayArray(20), Array(UInt16)),
    sigs SimpleAggregateFunction(groupUniqArrayArray(10), Array(String))
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (src, devid, day)
TTL day + INTERVAL 730 DAY;

TRUNCATE TABLE outside_1d;

INSERT INTO outside_1d (day, devid, src, first, last, denied, sessions, answered, taken, attacks, attacks_passed, ports, dsts, open_ports, sigs)
SELECT toDate(ts) AS day, devid, srcip AS src, toDateTime(min(ts), 'UTC') AS first, toDateTime(max(ts), 'UTC') AS last,
    toUInt64(countIf(den)) AS denied, toUInt64(countIf(tr AND NOT blk AND logid != '0000000020')) AS sessions, toUInt64(countIf(ans)) AS answered,
    toUInt64(sumIf(rcvddelta, tr AND NOT blk)) AS taken,
    toUInt64(countIf(NOT tr)) AS attacks, toUInt64(countIf(NOT tr AND action IN ('detected','passthrough','pass','pass_session','monitored','accept','allowed','permit'))) AS attacks_passed,
    groupUniqArrayIf(100)(dstport, den) AS ports, groupUniqArrayIf(100)(dstip, den) AS dsts, groupUniqArrayIf(20)(dstport, ans) AS open_ports,
    groupUniqArrayIf(10)(sig, NOT tr AND sig != '') AS sigs
FROM (
    SELECT ts, devid, srcip, dstip, dstport, action, logid, rcvddelta, if(attack != '', attack, virus) AS sig,
        type = 'traffic' AS tr, action IN ('deny','block','blocked','drop','dropped','reset','reject') AS blk,
        tr AND blk AND NOT (srcport IN (53, 80, 123, 443, 853, 993, 995, 5228, 8080, 8443) AND dstport >= 1024) AS den,
        tr AND NOT blk AND logid != '0000000020' AND rcvdbyte > if(proto = 6, 200, 0) AS ans
    FROM logs
    WHERE NOT (((srcip >= toIPv6('::ffff:10.0.0.0') AND srcip <= toIPv6('::ffff:10.255.255.255')) OR (srcip >= toIPv6('::ffff:172.16.0.0') AND srcip <= toIPv6('::ffff:172.31.255.255')) OR (srcip >= toIPv6('::ffff:192.168.0.0') AND srcip <= toIPv6('::ffff:192.168.255.255')) OR (srcip >= toIPv6('fc00::') AND srcip <= toIPv6('fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff'))) OR (srcip >= toIPv6('::') AND srcip <= toIPv6('::1')) OR (srcip >= toIPv6('::ffff:0.0.0.0') AND srcip <= toIPv6('::ffff:0.255.255.255')) OR (srcip >= toIPv6('::ffff:100.64.0.0') AND srcip <= toIPv6('::ffff:100.127.255.255')) OR (srcip >= toIPv6('::ffff:127.0.0.0') AND srcip <= toIPv6('::ffff:127.255.255.255')) OR (srcip >= toIPv6('::ffff:169.254.0.0') AND srcip <= toIPv6('::ffff:169.254.255.255')) OR (srcip >= toIPv6('::ffff:224.0.0.0') AND srcip <= toIPv6('::ffff:255.255.255.255')) OR srcip >= toIPv6('fe80::')) AND srcintfrole NOT IN ('lan', 'dmz')
        AND ((type = 'traffic' AND proto IN (6, 17) AND dstport != 0 AND (subtype = 'forward' OR (subtype = 'local' AND srcintf NOT IN (vd, 'unknown-0', 'unknown0') AND dstintfrole != 'wan')))
            OR (type = 'utm' AND subtype IN ('ips', 'virus', 'anomaly', 'waf'))) AND ts >= now() - INTERVAL 730 DAY
)
GROUP BY day, devid, src
HAVING denied + sessions + attacks > 0
SETTINGS max_threads = 2, max_memory_usage = 2000000000, max_bytes_before_external_group_by = 500000000;

CREATE MATERIALIZED VIEW IF NOT EXISTS outside_1d_mv TO outside_1d AS
SELECT toDate(ts) AS day, devid, srcip AS src, toDateTime(min(ts), 'UTC') AS first, toDateTime(max(ts), 'UTC') AS last,
    toUInt64(countIf(den)) AS denied, toUInt64(countIf(tr AND NOT blk AND logid != '0000000020')) AS sessions, toUInt64(countIf(ans)) AS answered,
    toUInt64(sumIf(rcvddelta, tr AND NOT blk)) AS taken,
    toUInt64(countIf(NOT tr)) AS attacks, toUInt64(countIf(NOT tr AND action IN ('detected','passthrough','pass','pass_session','monitored','accept','allowed','permit'))) AS attacks_passed,
    groupUniqArrayIf(100)(dstport, den) AS ports, groupUniqArrayIf(100)(dstip, den) AS dsts, groupUniqArrayIf(20)(dstport, ans) AS open_ports,
    groupUniqArrayIf(10)(sig, NOT tr AND sig != '') AS sigs
FROM (
    SELECT ts, devid, srcip, dstip, dstport, action, logid, rcvddelta, if(attack != '', attack, virus) AS sig,
        type = 'traffic' AS tr, action IN ('deny','block','blocked','drop','dropped','reset','reject') AS blk,
        tr AND blk AND NOT (srcport IN (53, 80, 123, 443, 853, 993, 995, 5228, 8080, 8443) AND dstport >= 1024) AS den,
        tr AND NOT blk AND logid != '0000000020' AND rcvdbyte > if(proto = 6, 200, 0) AS ans
    FROM logs
    WHERE NOT (((srcip >= toIPv6('::ffff:10.0.0.0') AND srcip <= toIPv6('::ffff:10.255.255.255')) OR (srcip >= toIPv6('::ffff:172.16.0.0') AND srcip <= toIPv6('::ffff:172.31.255.255')) OR (srcip >= toIPv6('::ffff:192.168.0.0') AND srcip <= toIPv6('::ffff:192.168.255.255')) OR (srcip >= toIPv6('fc00::') AND srcip <= toIPv6('fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff'))) OR (srcip >= toIPv6('::') AND srcip <= toIPv6('::1')) OR (srcip >= toIPv6('::ffff:0.0.0.0') AND srcip <= toIPv6('::ffff:0.255.255.255')) OR (srcip >= toIPv6('::ffff:100.64.0.0') AND srcip <= toIPv6('::ffff:100.127.255.255')) OR (srcip >= toIPv6('::ffff:127.0.0.0') AND srcip <= toIPv6('::ffff:127.255.255.255')) OR (srcip >= toIPv6('::ffff:169.254.0.0') AND srcip <= toIPv6('::ffff:169.254.255.255')) OR (srcip >= toIPv6('::ffff:224.0.0.0') AND srcip <= toIPv6('::ffff:255.255.255.255')) OR srcip >= toIPv6('fe80::')) AND srcintfrole NOT IN ('lan', 'dmz')
        AND ((type = 'traffic' AND proto IN (6, 17) AND dstport != 0 AND (subtype = 'forward' OR (subtype = 'local' AND srcintf NOT IN (vd, 'unknown-0', 'unknown0') AND dstintfrole != 'wan')))
            OR (type = 'utm' AND subtype IN ('ips', 'virus', 'anomaly', 'waf')))
)
GROUP BY day, devid, src
HAVING denied + sessions + attacks > 0
