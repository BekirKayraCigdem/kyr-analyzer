-- 0012: device_meta mezar taşı. Panelden silinen cihaz için deleted=1 satırı yazılır
-- (device_meta satırı silinmez). first_seen'i mezar taşından eski devices satırı
-- kayıtlı sayılmaz: silmeden hemen sonra collector'ın eski bellek kaydıyla yeniden
-- yazdığı satır cihazı geri getirmez. Silmeden sonra ilk kez görülen (yeni first_seen)
-- kayıt auto modundaki yeniden kaydolmadır. Ek sütun yalnız meta değişikliğidir.

ALTER TABLE device_meta ADD COLUMN IF NOT EXISTS deleted UInt8 DEFAULT 0;
