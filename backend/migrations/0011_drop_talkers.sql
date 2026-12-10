-- 0011: talkers_1h kaldırılır. (srcip, dstip) çiftine göre anahtarlı olduğu için
-- neredeyse logs kadar büyüktü ve 0009'dan beri top sorgularında okunmuyordu.
-- Önce besleyen MV (0003 ve 0006'da talkers_1h_mv), sonra tablo. İfadeler
-- yeniden çalıştırılabilir. Büyük tabloda max_table_size_to_drop (varsayılan
-- 50 GB) DROP'u reddedebileceğinden sorgu düzeyinde 0 (sınırsız) verilir.

DROP VIEW IF EXISTS talkers_1h_mv SYNC;

DROP TABLE IF EXISTS talkers_1h SYNC SETTINGS max_table_size_to_drop = 0;
