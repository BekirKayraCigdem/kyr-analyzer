ALTER TABLE collector_stats ADD COLUMN IF NOT EXISTS archive_failures UInt64 DEFAULT 0;
