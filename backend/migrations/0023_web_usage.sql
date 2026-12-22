-- 0023: web kullanımı özeti (hangi kullanıcı / adres hangi siteye ne kadar gitti).
-- kind: web = web süzgeci, dns = DNS süzgeci, app = uygulama denetimi (hostname taşıyanlar),
-- traffic = iletilen trafik (host = uygulama; bayt sayıları yalnız burada anlamlıdır).
-- user küçük harftir; boşsa kayıtta kullanıcı yoktur ve kimlik srcip'tir.
-- MV bırakılır, tablo logs'tan baştan doldurulur, MV en son yaratılır: dosya yeniden çalıştırılabilir.
DROP VIEW IF EXISTS web_1h_mv;

CREATE TABLE IF NOT EXISTS web_1h (
    hour DateTime('UTC'),
    kind LowCardinality(String),
    devid LowCardinality(String),
    vd LowCardinality(String),
    action LowCardinality(String),
    user String,
    srcip IPv6,
    host String,
    cat LowCardinality(String),
    cnt UInt64,
    sent_bytes UInt64,
    rcvd_bytes UInt64
)
ENGINE = SummingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (kind, hour, devid, vd, user, srcip, host, cat, action)
TTL hour + INTERVAL 730 DAY;

TRUNCATE TABLE web_1h;

INSERT INTO web_1h (hour, kind, devid, vd, action, user, srcip, host, cat, cnt, sent_bytes, rcvd_bytes)
SELECT hour, k, devid, vd, action, u, srcip, h, c, toUInt64(count()), toUInt64(sum(sentdelta)), toUInt64(sum(rcvddelta))
FROM (
    SELECT toStartOfHour(ts) AS hour, devid, vd, action, srcip, sentdelta, rcvddelta,
        multiIf(type = 'traffic', 'traffic', subtype = 'webfilter', 'web', subtype = 'dns', 'dns', 'app') AS k,
        lowerUTF8(if(user != '', user, extra['unauthuser'])) AS u,
        multiIf(type = 'traffic', if(app != '', toString(app), toString(service)), subtype = 'dns', lower(extra['qname']), lower(hostname)) AS h,
        multiIf(type = 'traffic', toString(appcat), subtype = 'app-ctrl', toString(app), extra['catdesc']) AS c
    FROM logs
    WHERE ts >= now() - INTERVAL 730 DAY AND ((type = 'utm' AND subtype IN ('webfilter', 'app-ctrl') AND hostname != '')
        OR (type = 'utm' AND subtype = 'dns' AND extra['qname'] != '' AND extra['eventtype'] != 'dns-query')
        OR (type = 'traffic' AND subtype = 'forward'))
)
GROUP BY hour, k, devid, vd, action, u, srcip, h, c
SETTINGS max_threads = 2, max_memory_usage = 2000000000, max_bytes_before_external_group_by = 500000000;

CREATE MATERIALIZED VIEW IF NOT EXISTS web_1h_mv TO web_1h AS
SELECT hour, k AS kind, devid, vd, action, u AS user, srcip, h AS host, c AS cat,
    toUInt64(count()) AS cnt, toUInt64(sum(sentdelta)) AS sent_bytes, toUInt64(sum(rcvddelta)) AS rcvd_bytes
FROM (
    SELECT toStartOfHour(ts) AS hour, devid, vd, action, srcip, sentdelta, rcvddelta,
        multiIf(type = 'traffic', 'traffic', subtype = 'webfilter', 'web', subtype = 'dns', 'dns', 'app') AS k,
        lowerUTF8(if(user != '', user, extra['unauthuser'])) AS u,
        multiIf(type = 'traffic', if(app != '', toString(app), toString(service)), subtype = 'dns', lower(extra['qname']), lower(hostname)) AS h,
        multiIf(type = 'traffic', toString(appcat), subtype = 'app-ctrl', toString(app), extra['catdesc']) AS c
    FROM logs
    WHERE (type = 'utm' AND subtype IN ('webfilter', 'app-ctrl') AND hostname != '')
        OR (type = 'utm' AND subtype = 'dns' AND extra['qname'] != '' AND extra['eventtype'] != 'dns-query')
        OR (type = 'traffic' AND subtype = 'forward')
)
GROUP BY hour, k, devid, vd, action, u, srcip, h, c
