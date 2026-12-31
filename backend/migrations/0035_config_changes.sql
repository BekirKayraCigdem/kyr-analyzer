-- 0035: güvenlik duvarındaki ayar değişiklikleri (değişiklik geçmişi sayfası).
-- Ham loglardan ayrı tutulur ki ham log silindikten sonra da kimin neyi değiştirdiği görülebilsin.
-- attr: FortiGate'in "alan[eski->yeni]" metni; old/new: Palo Alto özel log biçimindeki önceki/sonraki değer.
-- path Palo Alto'da tam yoldur; kaydetme (commit) satırlarında 'commit' yazar.
-- MV bırakılır, tablo logs'tan baştan doldurulur, MV en son yaratılır: dosya yeniden çalıştırılabilir.
DROP VIEW IF EXISTS config_changes_mv;

CREATE TABLE IF NOT EXISTS config_changes (
    day Date,
    ts DateTime64(3, 'UTC'),
    devid LowCardinality(String),
    vd LowCardinality(String),
    user String,
    via LowCardinality(String),
    src String,
    action LowCardinality(String),
    path String,
    obj String,
    attr String CODEC(ZSTD(3)),
    old String CODEC(ZSTD(3)),
    new String CODEC(ZSTD(3)),
    tid String
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(day)
ORDER BY (ts, devid)
TTL day + INTERVAL 730 DAY;

TRUNCATE TABLE config_changes;

INSERT INTO config_changes (day, ts, devid, vd, user, via, src, action, path, obj, attr, old, new, tid)
SELECT toDate(ts) AS day, ts, devid, vd, user, replaceRegexpOne(extra['ui'], '\\(.*\\)$', '') AS via,
    if(srcip != toIPv6('::'), replaceOne(toString(srcip), '::ffff:', ''), extract(extra['ui'], '\\(([0-9a-fA-F:.]+)\\)$')) AS src,
    toString(action) AS action, if(extra['cfgpath'] = '', 'commit', if(extra['pan_path'] != '', extra['pan_path'], extra['cfgpath'])) AS path, extra['cfgobj'] AS obj, extra['cfgattr'] AS attr,
    extra['pan_before'] AS old, extra['pan_after'] AS new, extra['cfgtid'] AS tid
FROM logs
WHERE type = 'event' AND subtype = 'system' AND (extra['cfgpath'] != '' OR (startsWith(action, 'commit') AND extra['pan_result'] != '')) AND ts >= now() - INTERVAL 730 DAY
SETTINGS max_threads = 2, max_memory_usage = 2000000000;

CREATE MATERIALIZED VIEW IF NOT EXISTS config_changes_mv TO config_changes AS
SELECT toDate(ts) AS day, ts, devid, vd, user, replaceRegexpOne(extra['ui'], '\\(.*\\)$', '') AS via,
    if(srcip != toIPv6('::'), replaceOne(toString(srcip), '::ffff:', ''), extract(extra['ui'], '\\(([0-9a-fA-F:.]+)\\)$')) AS src,
    toString(action) AS action, if(extra['cfgpath'] = '', 'commit', if(extra['pan_path'] != '', extra['pan_path'], extra['cfgpath'])) AS path, extra['cfgobj'] AS obj, extra['cfgattr'] AS attr,
    extra['pan_before'] AS old, extra['pan_after'] AS new, extra['cfgtid'] AS tid
FROM logs
WHERE type = 'event' AND subtype = 'system' AND (extra['cfgpath'] != '' OR (startsWith(action, 'commit') AND extra['pan_result'] != ''))
