-- 0031: güvenlik duvarının markası (fortinet | paloalto). Marka log satırının biçiminden anlaşılır.
-- Var olan cihazların hepsi FortiGate'tir. Yalnız meta değişikliğidir.
ALTER TABLE devices ADD COLUMN IF NOT EXISTS vendor LowCardinality(String) DEFAULT 'fortinet' AFTER transport;
