-- 0039: güvenlik puanının günlük geçmişi (güvenlik durumu sayfası). Gün rapor saat dilimine göredir.
-- devid boşsa satır bütün cihazların ortak puanıdır; günün son hesabı geçerlidir.
CREATE TABLE IF NOT EXISTS posture_1d (
    day Date,
    devid String,
    score UInt8,
    updated_at DateTime64(3, 'UTC')
)
ENGINE = ReplacingMergeTree(updated_at)
ORDER BY (devid, day)
TTL day + INTERVAL 400 DAY;
