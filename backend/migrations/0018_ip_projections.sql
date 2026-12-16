-- 0018: ips_1h / ips_1d için (side, kova, ip) toplam projeksiyonu.
-- Özetler (devid, vd, action) ile de anahtarlandığından dstip tarafı ham logun
-- yarısına yakın satır tutar; 100 M satırlık bench'te filtresiz 30g top dstip
-- p95 3,6 sn idi. Filtre devid/vd/action içermediğinde ClickHouse sorguyu bu
-- projeksiyondan cevaplar (30g dstip p95 0,47 sn, 24sa 0,22 sn); filtreli
-- sorgular ana tabloyu okumaya devam eder. SummingMergeTree projeksiyonu yalnız
-- deduplicate_merge_projection_mode='rebuild' ile kabul eder: birleştirmede
-- projeksiyon yeniden kurulur. Cihaz silme (devadmin Purge) bu tablolarda hafif
-- DELETE kullanır; lightweight_mutation_projection_mode='rebuild' olmadan
-- projeksiyonlu tablo hafif DELETE'i reddeder. MATERIALIZE eski parçaları arka
-- planda doldurur.
ALTER TABLE ips_1h MODIFY SETTING deduplicate_merge_projection_mode = 'rebuild', lightweight_mutation_projection_mode = 'rebuild';

ALTER TABLE ips_1d MODIFY SETTING deduplicate_merge_projection_mode = 'rebuild', lightweight_mutation_projection_mode = 'rebuild';

ALTER TABLE ips_1h ADD PROJECTION IF NOT EXISTS p_ip (SELECT side, hour, ip, sum(cnt), sum(sessions), sum(sent_bytes), sum(rcvd_bytes) GROUP BY side, hour, ip);

ALTER TABLE ips_1d ADD PROJECTION IF NOT EXISTS p_ip (SELECT side, day, ip, sum(cnt), sum(sessions), sum(sent_bytes), sum(rcvd_bytes) GROUP BY side, day, ip);

ALTER TABLE ips_1h MATERIALIZE PROJECTION p_ip;

ALTER TABLE ips_1d MATERIALIZE PROJECTION p_ip;
