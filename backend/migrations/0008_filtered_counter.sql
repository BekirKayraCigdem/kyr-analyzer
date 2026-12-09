-- Filtre kurallarıyla bilinçli atılan satırların sayacı (eski satırlar 0) ve
-- saklama için logs tablo ayarı: TTL süresi dolan parça yeniden yazılmaz,
-- bütün olarak düşürülür. İfadeler yeniden çalıştırılabilir.

ALTER TABLE collector_stats ADD COLUMN IF NOT EXISTS filtered UInt64 DEFAULT 0;

ALTER TABLE logs MODIFY SETTING ttl_only_drop_parts = 1;
