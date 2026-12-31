-- 0034: güvenlik duvarı kurallarının günlük kullanım özeti (kural temizliği sayfası).
-- pkey kuralın değişmeyen kimliğidir: FortiGate kural numarası, Palo Alto kural UUID'si (yoksa adı).
-- Oturum, bayt ve farklı adres/port sayıları yalnız iletilen trafikten; first/last güvenlik kayıtlarından da
-- beslenir: "yalnız güvenlik olaylarını logla" seçili kural kullanılmıyor görünmesin.
-- MV bırakılır, tablo logs'tan baştan doldurulur, MV en son yaratılır: dosya yeniden çalıştırılabilir.
DROP VIEW IF EXISTS policies_1d_mv;

CREATE TABLE IF NOT EXISTS policies_1d (
    day Date,
    devid LowCardinality(String),
    vd LowCardinality(String),
    pkey String,
    pid SimpleAggregateFunction(anyLast, UInt32),
    name AggregateFunction(argMax, String, DateTime64(3, 'UTC')),
    first SimpleAggregateFunction(min, DateTime('UTC')),
    last SimpleAggregateFunction(max, DateTime('UTC')),
    sessions SimpleAggregateFunction(sum, UInt64),
    blocked SimpleAggregateFunction(sum, UInt64),
    sent SimpleAggregateFunction(sum, UInt64),
    rcvd SimpleAggregateFunction(sum, UInt64),
    srcs AggregateFunction(uniqCombined(14), IPv6),
    dsts AggregateFunction(uniqCombined(14), IPv6),
    ports AggregateFunction(uniqCombined(14), UInt32),
    svcs SimpleAggregateFunction(groupUniqArrayArray(20), Array(String)),
    srcifs SimpleAggregateFunction(groupUniqArrayArray(10), Array(String)),
    dstifs SimpleAggregateFunction(groupUniqArrayArray(10), Array(String))
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (devid, vd, pkey, day)
TTL day + INTERVAL 730 DAY;

TRUNCATE TABLE policies_1d;

INSERT INTO policies_1d (day, devid, vd, pkey, pid, name, first, last, sessions, blocked, sent, rcvd, srcs, dsts, ports, svcs, srcifs, dstifs)
SELECT toDate(ts) AS day, devid, vd, k AS pkey, anyLast(policyid) AS pid,
    argMaxState(toString(policyname), ts) AS name, toDateTime(min(ts), 'UTC') AS first, toDateTime(max(ts), 'UTC') AS last,
    toUInt64(countIf(tr AND logid != '0000000020')) AS sessions,
    toUInt64(countIf(tr AND logid != '0000000020' AND action IN ('deny','block','blocked','drop','dropped','reset','reject'))) AS blocked,
    toUInt64(sumIf(sentdelta, tr)) AS sent, toUInt64(sumIf(rcvddelta, tr)) AS rcvd,
    uniqCombinedStateIf(14)(srcip, tr) AS srcs, uniqCombinedStateIf(14)(dstip, tr) AS dsts,
    uniqCombinedStateIf(14)(toUInt32(proto * 65536 + dstport), tr AND dstport != 0) AS ports,
    groupUniqArrayIf(20)(svc, tr AND svc != '') AS svcs, groupUniqArrayIf(10)(sif, tr AND sif != '') AS srcifs, groupUniqArrayIf(10)(dif, tr AND dif != '') AS dstifs
FROM (
    SELECT ts, devid, vd, policyid, policyname, action, srcip, dstip, proto, dstport, logid, sentdelta, rcvddelta,
        toString(service) AS svc, toString(srcintf) AS sif, toString(dstintf) AS dif, type = 'traffic' AS tr,
        multiIf(policyid = 0, if(poluuid != '', poluuid, toString(policyname)),
            extra['policytype'] IN ('', 'policy', 'policy6', 'security-policy'), toString(policyid),
            concat(extra['policytype'], ':', toString(policyid))) AS k
    FROM logs
    WHERE ((type = 'traffic' AND subtype = 'forward') OR (type = 'utm' AND subtype != 'anomaly'))
        AND (policyid != 0 OR policyname NOT IN ('', 'interzone-default', 'intrazone-default'))
        AND extra['policytype'] NOT IN ('local-in-policy', 'local-in-policy6', 'DoS-policy', 'DoS-policy6', 'sniffer') AND ts >= now() - INTERVAL 730 DAY
)
GROUP BY day, devid, vd, pkey
SETTINGS max_threads = 2, max_memory_usage = 2000000000, max_bytes_before_external_group_by = 500000000;

CREATE MATERIALIZED VIEW IF NOT EXISTS policies_1d_mv TO policies_1d AS
SELECT toDate(ts) AS day, devid, vd, k AS pkey, anyLast(policyid) AS pid,
    argMaxState(toString(policyname), ts) AS name, toDateTime(min(ts), 'UTC') AS first, toDateTime(max(ts), 'UTC') AS last,
    toUInt64(countIf(tr AND logid != '0000000020')) AS sessions,
    toUInt64(countIf(tr AND logid != '0000000020' AND action IN ('deny','block','blocked','drop','dropped','reset','reject'))) AS blocked,
    toUInt64(sumIf(sentdelta, tr)) AS sent, toUInt64(sumIf(rcvddelta, tr)) AS rcvd,
    uniqCombinedStateIf(14)(srcip, tr) AS srcs, uniqCombinedStateIf(14)(dstip, tr) AS dsts,
    uniqCombinedStateIf(14)(toUInt32(proto * 65536 + dstport), tr AND dstport != 0) AS ports,
    groupUniqArrayIf(20)(svc, tr AND svc != '') AS svcs, groupUniqArrayIf(10)(sif, tr AND sif != '') AS srcifs, groupUniqArrayIf(10)(dif, tr AND dif != '') AS dstifs
FROM (
    SELECT ts, devid, vd, policyid, policyname, action, srcip, dstip, proto, dstport, logid, sentdelta, rcvddelta,
        toString(service) AS svc, toString(srcintf) AS sif, toString(dstintf) AS dif, type = 'traffic' AS tr,
        multiIf(policyid = 0, if(poluuid != '', poluuid, toString(policyname)),
            extra['policytype'] IN ('', 'policy', 'policy6', 'security-policy'), toString(policyid),
            concat(extra['policytype'], ':', toString(policyid))) AS k
    FROM logs
    WHERE ((type = 'traffic' AND subtype = 'forward') OR (type = 'utm' AND subtype != 'anomaly'))
        AND (policyid != 0 OR policyname NOT IN ('', 'interzone-default', 'intrazone-default'))
        AND extra['policytype'] NOT IN ('local-in-policy', 'local-in-policy6', 'DoS-policy', 'DoS-policy6', 'sniffer')
)
GROUP BY day, devid, vd, pkey;

-- İncelenen bulgular listeden kalkar; işaret yalnız verildiği bulgu (finding) için geçerlidir. done_at = 1970: işaret kaldırıldı.
CREATE TABLE IF NOT EXISTS policy_marks (
    devid String,
    vd String,
    pkey String,
    finding LowCardinality(String),
    done_by String,
    done_at DateTime64(3, 'UTC'),
    updated_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(updated_at)
ORDER BY (devid, vd, pkey)
