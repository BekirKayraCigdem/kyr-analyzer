-- 0026: kişinin küçük harfli adı ayrı sütunda. FSSO adı extra['unauthuser'] içinde geldiği için kişi
-- süzgeci bütün extra'yı okuyordu (günde 25 milyon kayıtta kullanıcı raporu zaman aşımına uğruyordu).
-- Eski kayıtlar arka planda doldurulur; bitene kadar değer okurken hesaplanır, sonuç değişmez.
ALTER TABLE logs ADD COLUMN IF NOT EXISTS who LowCardinality(String) MATERIALIZED lowerUTF8(if(user != '', user, extra['unauthuser'])) CODEC(ZSTD(3));

ALTER TABLE logs MATERIALIZE COLUMN who;
