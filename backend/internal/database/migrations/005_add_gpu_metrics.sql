ALTER TABLE infrastructure_metrics
    ADD COLUMN IF NOT EXISTS gpus JSONB NOT NULL DEFAULT '[]'::jsonb;
