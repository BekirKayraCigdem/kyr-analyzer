-- Panel oturumları: API yeniden başlayınca (güncelleme) kullanıcılar oturumdan düşmez.
-- Çerezdeki değer saklanmaz, yalnız SHA-256 özeti yazılır. dropped=1 kapatılmış oturumdur ve
-- hep kazanır: okuma max(dropped) ile yapılır, geç yazılan bir satır kapatılanı geri açamaz.
CREATE TABLE IF NOT EXISTS sessions (
    hash String,
    username String,
    issued DateTime64(3, 'UTC'),
    expires DateTime64(3, 'UTC'),
    ip String,
    user_agent String,
    dropped UInt8
)
ENGINE = ReplacingMergeTree(dropped)
ORDER BY hash
TTL toDateTime(expires) + INTERVAL 1 DAY;
