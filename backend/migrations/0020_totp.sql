-- TOTP iki adımlı doğrulama: users tablosuna sır, etkin bayrağı ve kurtarma kodu özetleri eklenir.
ALTER TABLE users ADD COLUMN IF NOT EXISTS totp_secret String DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS totp_enabled UInt8 DEFAULT 0;
ALTER TABLE users ADD COLUMN IF NOT EXISTS totp_recovery Array(String) DEFAULT [];
