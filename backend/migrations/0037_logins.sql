-- 0037: kullanıcı ve yönetici girişlerinin saatlik özeti (hesap güvenliği sayfası ve şüpheli giriş uyarıları).
-- kind: vpn | admin. usr küçük harflidir; siteler arası tüneller (kullanıcısı olmayan) alınmaz.
-- Tek SSL-VPN girişi iki kayıt açar (ssl-web ve ssl-tunnel): ok ve web ayrı sayılır, okurken büyüğü alınır.
-- Olmayan zamanlar: first_ok uzak gelecek (2096), last_ok ve last_fail 1970.
-- MV bırakılır, tablo logs'tan baştan doldurulur, MV en son yaratılır: dosya yeniden çalıştırılabilir.
DROP VIEW IF EXISTS logins_1h_mv;

CREATE TABLE IF NOT EXISTS logins_1h (
    hour DateTime('UTC'),
    devid LowCardinality(String),
    kind LowCardinality(String),
    usr String,
    src IPv6,
    ok SimpleAggregateFunction(sum, UInt64),
    web SimpleAggregateFunction(sum, UInt64),
    fail SimpleAggregateFunction(sum, UInt64),
    first_ok SimpleAggregateFunction(min, DateTime('UTC')),
    last_ok SimpleAggregateFunction(max, DateTime('UTC')),
    last_fail SimpleAggregateFunction(max, DateTime('UTC'))
)
ENGINE = AggregatingMergeTree
PARTITION BY toYYYYMM(hour)
ORDER BY (usr, kind, devid, hour, src)
TTL hour + INTERVAL 730 DAY;

TRUNCATE TABLE logins_1h;

INSERT INTO logins_1h (hour, devid, kind, usr, src, ok, web, fail, first_ok, last_ok, last_fail)
SELECT toStartOfHour(ts) AS hour, devid, k AS kind, usr, ip AS src,
    toUInt64(countIf(good AND NOT portal)) AS ok, toUInt64(countIf(good AND portal)) AS web, toUInt64(countIf(NOT good)) AS fail,
    if(countIf(good) > 0, toDateTime(minIf(ts, good), 'UTC'), toDateTime(4000000000, 'UTC')) AS first_ok, toDateTime(maxIf(ts, good), 'UTC') AS last_ok, toDateTime(maxIf(ts, NOT good), 'UTC') AS last_fail
FROM (
    SELECT ts, devid, if(subtype = 'vpn', 'vpn', 'admin') AS k,
        lower(arrayFirst(x -> x != '' AND lower(x) != 'n/a' AND x != extra['vpntunnel'] AND toIPv4OrNull(x) IS NULL AND toIPv6OrNull(x) IS NULL, [extra['xauthuser'], extra['eapuser'], toString(user)])) AS usr,
        if(srcip != toIPv6('::'), srcip, toIPv6OrDefault(extra['remip'])) AS ip,
        action = 'tunnel-up' OR (action = 'login' AND extra['status'] = 'success') AS good,
        lower(extra['tunneltype']) = 'ssl-web' AS portal
    FROM logs
    WHERE type = 'event' AND ((subtype = 'vpn' AND (action IN ('tunnel-up', 'ssl-login-fail') OR (action IN ('login', 'authentication', 'auth-logon') AND extra['status'] IN ('failed', 'failure'))))
        OR (subtype = 'system' AND action = 'login' AND extra['status'] IN ('success', 'failed', 'failure'))) AND usr != '' AND ts >= now() - INTERVAL 730 DAY
)
GROUP BY hour, devid, kind, usr, src
SETTINGS max_threads = 2, max_memory_usage = 2000000000, max_bytes_before_external_group_by = 500000000;

CREATE MATERIALIZED VIEW IF NOT EXISTS logins_1h_mv TO logins_1h AS
SELECT toStartOfHour(ts) AS hour, devid, k AS kind, usr, ip AS src,
    toUInt64(countIf(good AND NOT portal)) AS ok, toUInt64(countIf(good AND portal)) AS web, toUInt64(countIf(NOT good)) AS fail,
    if(countIf(good) > 0, toDateTime(minIf(ts, good), 'UTC'), toDateTime(4000000000, 'UTC')) AS first_ok, toDateTime(maxIf(ts, good), 'UTC') AS last_ok, toDateTime(maxIf(ts, NOT good), 'UTC') AS last_fail
FROM (
    SELECT ts, devid, if(subtype = 'vpn', 'vpn', 'admin') AS k,
        lower(arrayFirst(x -> x != '' AND lower(x) != 'n/a' AND x != extra['vpntunnel'] AND toIPv4OrNull(x) IS NULL AND toIPv6OrNull(x) IS NULL, [extra['xauthuser'], extra['eapuser'], toString(user)])) AS usr,
        if(srcip != toIPv6('::'), srcip, toIPv6OrDefault(extra['remip'])) AS ip,
        action = 'tunnel-up' OR (action = 'login' AND extra['status'] = 'success') AS good,
        lower(extra['tunneltype']) = 'ssl-web' AS portal
    FROM logs
    WHERE type = 'event' AND ((subtype = 'vpn' AND (action IN ('tunnel-up', 'ssl-login-fail') OR (action IN ('login', 'authentication', 'auth-logon') AND extra['status'] IN ('failed', 'failure'))))
        OR (subtype = 'system' AND action = 'login' AND extra['status'] IN ('success', 'failed', 'failure'))) AND usr != ''
)
GROUP BY hour, devid, kind, usr, src
