-- Collection sections are independently optional. Existing rows retain their
-- values; NULL now means that a collector could not provide that reading.
-- Rollback note: restoring NOT NULL requires resolving every NULL introduced
-- after this migration. No truthful replacement can be inferred, so do not
-- backfill zeros; use a forward-only rollback plan unless readings are recovered.
ALTER TABLE infrastructure_metrics
    ALTER COLUMN cpu_usage_percent DROP NOT NULL,
    ALTER COLUMN memory_total_bytes DROP NOT NULL,
    ALTER COLUMN memory_used_bytes DROP NOT NULL,
    ALTER COLUMN memory_available_bytes DROP NOT NULL,
    ALTER COLUMN memory_used_percent DROP NOT NULL;
