-- Engelin hangi olay yüzünden açıldığı.
ALTER TABLE bans ADD COLUMN IF NOT EXISTS incident String DEFAULT '';
