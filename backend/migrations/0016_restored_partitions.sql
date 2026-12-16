-- restored_partitions: geri yüklenen (restore) logs partition'ları için sabitleme kayıtları.
-- Janitor, keep_until geçmeden sabitlenmiş partition'ı düşürmez. Son yazım kazanır
-- (ReplacingMergeTree, restored_at), okurken FINAL kullanılır; deleted=1 sabitlemeyi
-- kaldırır (release) ve satır tutulur ki birleşme kaldırmayı geri almasın.

CREATE TABLE IF NOT EXISTS restored_partitions (
    partition String,
    restored_at DateTime64(3, 'UTC'),
    keep_until DateTime,
    deleted UInt8
)
ENGINE = ReplacingMergeTree(restored_at)
ORDER BY partition;

-- archives: janitor'ın aldığı günlük arşivlerin (Disk('backups','archive/logs-<id>.zip'))
-- kaydı. ClickHouse yedek dosyalarını SQL ile listeleyemez (system.backups yeniden
-- başlatmada boşalır), bu yüzden arşivler başarıyla alınınca burada kaydedilir.
CREATE TABLE IF NOT EXISTS archives (
    partition String,
    created_at DateTime64(3, 'UTC'),
    bytes UInt64
)
ENGINE = ReplacingMergeTree(created_at)
ORDER BY partition;
