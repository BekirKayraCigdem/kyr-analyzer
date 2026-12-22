-- 0028: ips_1d özetinden trafik dışı baytlar çıkarılır. Web süzgeci kayıtları oturumun toplam baytını her
-- adreste yeniden yazar, VPN sayaçları birikimlidir; bu özetlerde tür sütunu olmadığından okurken
-- ayrılamaz. Yeni kayıtlarda düzeltme toplayıcıdadır, burada geçmiş onarılır: eski özetten, ham logların
-- trafik dışı baytı düşülür (sayılar değişmez, ham logu silinmiş günler olduğu gibi kalır).
-- Yeni tablo hazırlanıp en son takas edilir: dosya takastan önce kesilirse baştan güvenle çalışır.
DROP TABLE IF EXISTS ips_1d_new;

CREATE TABLE ips_1d_new AS ips_1d;

INSERT INTO ips_1d_new (side, day, devid, vd, action, ip, cnt, sessions, sent_bytes, rcvd_bytes)
SELECT side, day, devid, vd, action, ip, sum(c), sum(s), toUInt64(greatest(sum(tx), 0)), toUInt64(greatest(sum(rx), 0))
FROM (
    SELECT toString(side) AS side, day, devid, vd, action, ip, cnt AS c, sessions AS s, toInt64(sent_bytes) AS tx, toInt64(rcvd_bytes) AS rx FROM ips_1d
    UNION ALL
    SELECT x.1 AS side, toDate(ts) AS day, devid, vd, action, x.2 AS ip, toUInt64(0), toUInt64(0), -toInt64(sum(sentdelta)), -toInt64(sum(rcvddelta))
    FROM logs ARRAY JOIN [('src', srcip), ('dst', dstip)] AS x
    WHERE type NOT IN ('traffic', 'unparsed') AND (sentdelta > 0 OR rcvddelta > 0)
    GROUP BY side, day, devid, vd, action, ip
)
GROUP BY side, day, devid, vd, action, ip
HAVING sum(c) > 0
SETTINGS max_threads = 2, max_memory_usage = 2000000000, max_bytes_before_external_group_by = 500000000;

EXCHANGE TABLES ips_1d AND ips_1d_new;

DROP TABLE IF EXISTS ips_1d_new;
