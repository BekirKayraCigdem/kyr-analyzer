-- 0015: logs codec iyileştirmesi + soğuk veri yeniden sıkıştırma. Ölçüm (gerçek veri):
-- ts DoubleDelta -> Delta -%15, sessionid Delta -%23, raw ZSTD(3) -> ZSTD(9) -%20.
-- Yeni parçalara uygulanır; mevcut parçalar birleşmelerle dönüşür. Tüm ifadeler
-- yeniden çalıştırılabilir (MODIFY COLUMN CODEC / MODIFY TTL idempotenttir).
-- Tablo TTL'i: 2 günden eski parçalar arka planda ZSTD(19) ile yeniden sıkıştırılır
-- (retention.raw_days kancası DELETE maddesini bunun yanına ekler, RECOMPRESS'i korur).

ALTER TABLE logs MODIFY COLUMN ts DateTime64(3, 'UTC') CODEC(Delta, ZSTD(3));

ALTER TABLE logs MODIFY COLUMN received_at DateTime64(3, 'UTC') CODEC(Delta, ZSTD(3));

ALTER TABLE logs MODIFY COLUMN sessionid UInt64 CODEC(Delta, ZSTD(3));

ALTER TABLE logs MODIFY COLUMN raw String CODEC(ZSTD(6));

ALTER TABLE logs MODIFY COLUMN msg String CODEC(ZSTD(6));

ALTER TABLE logs MODIFY COLUMN url String CODEC(ZSTD(6));

ALTER TABLE logs MODIFY COLUMN extra Map(String, String) CODEC(ZSTD(6));

ALTER TABLE logs MODIFY TTL toDateTime(ts) + INTERVAL 2 DAY RECOMPRESS CODEC(ZSTD(19)) SETTINGS materialize_ttl_after_modify = 0
