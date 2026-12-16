-- archives.deleted: silinmesi istenen arşivler. Satır tutulur (deleted=1, daha yeni created_at ile
-- ReplacingMergeTree'de önceki satırın yerine geçer); host ajanının archive-prune işi bu kimliklerin
-- dosyalarını data/clickhouse/backups/archive/ altından kaldırır. Listeleme deleted=0 olanları gösterir.
ALTER TABLE archives ADD COLUMN IF NOT EXISTS deleted UInt8 DEFAULT 0;
