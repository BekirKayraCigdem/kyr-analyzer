-- 0036: internetten ulaşılabilen servislerin günlük özeti (dışa açık servisler sayfası).
-- Yalnız güvenlik duvarının geçirdiği TCP/UDP trafik sayılır; engellenen taramalar servis değildir.
-- pub/pport internetten görünen, srv/sport arkadaki adres ve porttur (hedef NAT yoksa aynıdır).
-- local = 1: güvenlik duvarının kendi servisi (yönetim, VPN). answered: karşılık alınan oturum; TCP'de 200 bayt
-- ve altı yalnız el sıkışma ya da RST olabilir. first_ok ilk yanıtın zamanıdır; yanıt yoksa uzak gelecek (2096). attacks satırlarında NAT bilgisi yoktur, okurken servise eşlenir.
-- MV bırakılır, tablo logs'tan baştan doldurulur, MV en son yaratılır: dosya yeniden çalıştırılabilir.
DROP VIEW IF EXISTS exposed_1d_mv;

CREATE TABLE IF NOT EXISTS exposed_1d (
    day Date,
    devid LowCardinality(String),
    vd LowCardinality(String),
    local UInt8,
    pub IPv6,
    pport UInt16,
    srv IPv6,
    sport UInt16,
    proto UInt8,
    first SimpleAggregateFunction(min, DateTime('UTC')),
    last SimpleAggregateFunction(max, DateTime('UTC')),
    first_ok SimpleAggregateFunction(min, DateTime('UTC')),
    sessions SimpleAggregateFunction(sum, UInt64),
    answered SimpleAggregateFunction(sum, UInt64),
    sent SimpleAggregateFunction(sum, UInt64),
    rcvd SimpleAggregateFunction(sum, UInt64),
    srcs AggregateFunction(uniqCombined(12), IPv6),
    ccs SimpleAggregateFunction(groupUniqArrayArray(50), Array(String)),
    svcs SimpleAggregateFunction(groupUniqArrayArray(5), Array(String)),
    apps SimpleAggregateFunction(groupUniqArrayArray(5), Array(String)),
    pols SimpleAggregateFunction(groupUniqArrayArray(5), Array(String)),
    attacks SimpleAggregateFunction(sum, UInt64),
    attacks_passed SimpleAggregateFunction(sum, UInt64),
    sigs SimpleAggregateFunction(groupUniqArrayArray(5), Array(String))
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (devid, vd, local, srv, sport, proto, pub, pport, day)
TTL day + INTERVAL 730 DAY;

TRUNCATE TABLE exposed_1d;

INSERT INTO exposed_1d (day, devid, vd, local, pub, pport, srv, sport, proto, first, last, first_ok, sessions, answered, sent, rcvd, srcs, ccs, svcs, apps, pols, attacks, attacks_passed, sigs)
SELECT toDate(ts) AS day, devid, vd, loc AS local, dstip AS pub, dstport AS pport, s AS srv, sp AS sport, proto,
    toDateTime(min(ts), 'UTC') AS first, toDateTime(max(ts), 'UTC') AS last,
    if(answered > 0, toDateTime(minIf(ts, tr AND logid != '0000000020' AND rcvdbyte > if(proto = 6, 200, 0)), 'UTC'), toDateTime(4000000000, 'UTC')) AS first_ok,
    toUInt64(countIf(tr AND logid != '0000000020')) AS sessions,
    toUInt64(countIf(tr AND logid != '0000000020' AND rcvdbyte > if(proto = 6, 200, 0))) AS answered,
    toUInt64(sumIf(sentdelta, tr)) AS sent, toUInt64(sumIf(rcvddelta, tr)) AS rcvd,
    uniqCombinedStateIf(12)(srcip, tr) AS srcs, groupUniqArrayIf(50)(cc, tr AND cc NOT IN ('', 'Reserved')) AS ccs,
    groupUniqArrayIf(5)(svc, tr AND svc != '') AS svcs, groupUniqArrayIf(5)(ap, tr AND ap != '') AS apps,
    groupUniqArrayIf(5)(concat(toString(policyid), '|', pn), tr AND NOT (policyid = 0 AND pn = '')) AS pols,
    toUInt64(countIf(NOT tr)) AS attacks, toUInt64(countIf(NOT tr AND action IN ('detected','passthrough','pass','pass_session','monitored','accept','allowed','permit'))) AS attacks_passed,
    groupUniqArrayIf(5)(sig, NOT tr AND sig != '') AS sigs
FROM (
    SELECT ts, devid, vd, action, srcip, dstip, dstport, proto, logid, rcvdbyte, sentdelta, rcvddelta, policyid,
        toString(policyname) AS pn, toString(srccountry) AS cc, toString(service) AS svc, toString(app) AS ap, if(attack != '', attack, virus) AS sig,
        type = 'traffic' AS tr, toUInt8(type = 'traffic' AND subtype = 'local') AS loc,
        type = 'traffic' AND position(trandisp, 'dnat') > 0 AND toIPv6OrDefault(extra['tranip']) != toIPv6('::') AS nat,
        if(nat, toIPv6OrDefault(extra['tranip']), dstip) AS s,
        if(nat AND toUInt16OrZero(extra['tranport']) != 0, toUInt16OrZero(extra['tranport']), dstport) AS sp
    FROM logs
    WHERE proto IN (6, 17) AND dstport != 0 AND NOT (((srcip >= toIPv6('::ffff:10.0.0.0') AND srcip <= toIPv6('::ffff:10.255.255.255')) OR (srcip >= toIPv6('::ffff:172.16.0.0') AND srcip <= toIPv6('::ffff:172.31.255.255')) OR (srcip >= toIPv6('::ffff:192.168.0.0') AND srcip <= toIPv6('::ffff:192.168.255.255')) OR (srcip >= toIPv6('fc00::') AND srcip <= toIPv6('fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff'))) OR (srcip >= toIPv6('::') AND srcip <= toIPv6('::1')) OR (srcip >= toIPv6('::ffff:0.0.0.0') AND srcip <= toIPv6('::ffff:0.255.255.255')) OR (srcip >= toIPv6('::ffff:100.64.0.0') AND srcip <= toIPv6('::ffff:100.127.255.255')) OR (srcip >= toIPv6('::ffff:127.0.0.0') AND srcip <= toIPv6('::ffff:127.255.255.255')) OR (srcip >= toIPv6('::ffff:169.254.0.0') AND srcip <= toIPv6('::ffff:169.254.255.255')) OR (srcip >= toIPv6('::ffff:224.0.0.0') AND srcip <= toIPv6('::ffff:255.255.255.255')) OR srcip >= toIPv6('fe80::'))
        AND ((type = 'traffic' AND action NOT IN ('deny','block','blocked','drop','dropped','reset','reject')
                AND ((subtype = 'forward' AND (((s >= toIPv6('::ffff:10.0.0.0') AND s <= toIPv6('::ffff:10.255.255.255')) OR (s >= toIPv6('::ffff:172.16.0.0') AND s <= toIPv6('::ffff:172.31.255.255')) OR (s >= toIPv6('::ffff:192.168.0.0') AND s <= toIPv6('::ffff:192.168.255.255')) OR (s >= toIPv6('fc00::') AND s <= toIPv6('fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff'))) OR (srcintfrole = 'wan' AND dstintfrole != 'wan')))
                    OR (subtype = 'local' AND srcintf NOT IN (vd, 'unknown-0', 'unknown0') AND dstintfrole != 'wan')))
            OR (type = 'utm' AND subtype IN ('ips', 'virus', 'waf'))) AND ts >= now() - INTERVAL 730 DAY
)
GROUP BY day, devid, vd, local, pub, pport, srv, sport, proto
SETTINGS max_threads = 2, max_memory_usage = 2000000000, max_bytes_before_external_group_by = 500000000;

CREATE MATERIALIZED VIEW IF NOT EXISTS exposed_1d_mv TO exposed_1d AS
SELECT toDate(ts) AS day, devid, vd, loc AS local, dstip AS pub, dstport AS pport, s AS srv, sp AS sport, proto,
    toDateTime(min(ts), 'UTC') AS first, toDateTime(max(ts), 'UTC') AS last,
    if(answered > 0, toDateTime(minIf(ts, tr AND logid != '0000000020' AND rcvdbyte > if(proto = 6, 200, 0)), 'UTC'), toDateTime(4000000000, 'UTC')) AS first_ok,
    toUInt64(countIf(tr AND logid != '0000000020')) AS sessions,
    toUInt64(countIf(tr AND logid != '0000000020' AND rcvdbyte > if(proto = 6, 200, 0))) AS answered,
    toUInt64(sumIf(sentdelta, tr)) AS sent, toUInt64(sumIf(rcvddelta, tr)) AS rcvd,
    uniqCombinedStateIf(12)(srcip, tr) AS srcs, groupUniqArrayIf(50)(cc, tr AND cc NOT IN ('', 'Reserved')) AS ccs,
    groupUniqArrayIf(5)(svc, tr AND svc != '') AS svcs, groupUniqArrayIf(5)(ap, tr AND ap != '') AS apps,
    groupUniqArrayIf(5)(concat(toString(policyid), '|', pn), tr AND NOT (policyid = 0 AND pn = '')) AS pols,
    toUInt64(countIf(NOT tr)) AS attacks, toUInt64(countIf(NOT tr AND action IN ('detected','passthrough','pass','pass_session','monitored','accept','allowed','permit'))) AS attacks_passed,
    groupUniqArrayIf(5)(sig, NOT tr AND sig != '') AS sigs
FROM (
    SELECT ts, devid, vd, action, srcip, dstip, dstport, proto, logid, rcvdbyte, sentdelta, rcvddelta, policyid,
        toString(policyname) AS pn, toString(srccountry) AS cc, toString(service) AS svc, toString(app) AS ap, if(attack != '', attack, virus) AS sig,
        type = 'traffic' AS tr, toUInt8(type = 'traffic' AND subtype = 'local') AS loc,
        type = 'traffic' AND position(trandisp, 'dnat') > 0 AND toIPv6OrDefault(extra['tranip']) != toIPv6('::') AS nat,
        if(nat, toIPv6OrDefault(extra['tranip']), dstip) AS s,
        if(nat AND toUInt16OrZero(extra['tranport']) != 0, toUInt16OrZero(extra['tranport']), dstport) AS sp
    FROM logs
    WHERE proto IN (6, 17) AND dstport != 0 AND NOT (((srcip >= toIPv6('::ffff:10.0.0.0') AND srcip <= toIPv6('::ffff:10.255.255.255')) OR (srcip >= toIPv6('::ffff:172.16.0.0') AND srcip <= toIPv6('::ffff:172.31.255.255')) OR (srcip >= toIPv6('::ffff:192.168.0.0') AND srcip <= toIPv6('::ffff:192.168.255.255')) OR (srcip >= toIPv6('fc00::') AND srcip <= toIPv6('fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff'))) OR (srcip >= toIPv6('::') AND srcip <= toIPv6('::1')) OR (srcip >= toIPv6('::ffff:0.0.0.0') AND srcip <= toIPv6('::ffff:0.255.255.255')) OR (srcip >= toIPv6('::ffff:100.64.0.0') AND srcip <= toIPv6('::ffff:100.127.255.255')) OR (srcip >= toIPv6('::ffff:127.0.0.0') AND srcip <= toIPv6('::ffff:127.255.255.255')) OR (srcip >= toIPv6('::ffff:169.254.0.0') AND srcip <= toIPv6('::ffff:169.254.255.255')) OR (srcip >= toIPv6('::ffff:224.0.0.0') AND srcip <= toIPv6('::ffff:255.255.255.255')) OR srcip >= toIPv6('fe80::'))
        AND ((type = 'traffic' AND action NOT IN ('deny','block','blocked','drop','dropped','reset','reject')
                AND ((subtype = 'forward' AND (((s >= toIPv6('::ffff:10.0.0.0') AND s <= toIPv6('::ffff:10.255.255.255')) OR (s >= toIPv6('::ffff:172.16.0.0') AND s <= toIPv6('::ffff:172.31.255.255')) OR (s >= toIPv6('::ffff:192.168.0.0') AND s <= toIPv6('::ffff:192.168.255.255')) OR (s >= toIPv6('fc00::') AND s <= toIPv6('fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff'))) OR (srcintfrole = 'wan' AND dstintfrole != 'wan')))
                    OR (subtype = 'local' AND srcintf NOT IN (vd, 'unknown-0', 'unknown0') AND dstintfrole != 'wan')))
            OR (type = 'utm' AND subtype IN ('ips', 'virus', 'waf')))
)
GROUP BY day, devid, vd, local, pub, pport, srv, sport, proto
