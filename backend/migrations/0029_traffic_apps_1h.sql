-- 0029: apps_1h özetinden trafik dışı baytlar çıkarılır. Web süzgeci kayıtları oturumun toplam baytını her
-- adreste yeniden yazar, VPN sayaçları birikimlidir; bu özetlerde tür sütunu olmadığından okurken
-- ayrılamaz. Yeni kayıtlarda düzeltme toplayıcıdadır, burada geçmiş onarılır: eski özetten, ham logların
-- trafik dışı baytı düşülür (sayılar değişmez, ham logu silinmiş günler olduğu gibi kalır).
-- Yeni tablo hazırlanıp en son takas edilir: dosya takastan önce kesilirse baştan güvenle çalışır.
DROP TABLE IF EXISTS apps_1h_new;

CREATE TABLE apps_1h_new AS apps_1h;

INSERT INTO apps_1h_new (hour, devid, vd, action, app, appcat, cnt, sessions, sent_bytes, rcvd_bytes)
SELECT hour, devid, vd, action, app, appcat, sum(c), sum(s), toUInt64(greatest(sum(tx), 0)), toUInt64(greatest(sum(rx), 0))
FROM (
    SELECT hour, devid, vd, action, app, appcat, cnt AS c, sessions AS s, toInt64(sent_bytes) AS tx, toInt64(rcvd_bytes) AS rx FROM apps_1h
    UNION ALL
    SELECT toStartOfHour(ts) AS hour, devid, vd, action, app, appcat, toUInt64(0), toUInt64(0), -toInt64(sum(sentdelta)), -toInt64(sum(rcvddelta))
    FROM logs
    WHERE type NOT IN ('traffic', 'unparsed') AND (sentdelta > 0 OR rcvddelta > 0)
    GROUP BY hour, devid, vd, action, app, appcat
)
GROUP BY hour, devid, vd, action, app, appcat
HAVING sum(c) > 0
SETTINGS max_threads = 2, max_memory_usage = 2000000000, max_bytes_before_external_group_by = 500000000;

EXCHANGE TABLES apps_1h AND apps_1h_new;

DROP TABLE IF EXISTS apps_1h_new;
