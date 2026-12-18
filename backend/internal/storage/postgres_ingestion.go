package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
	"github.com/aadityya4real/sentinel/backend/internal/eventstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const rollbackTimeout = 2 * time.Second

// PostgreSQLIngestionStore commits each metric together with its immutable event.
type PostgreSQLIngestionStore struct {
	pool *pgxpool.Pool
}

// NewPostgreSQLIngestionStore creates an ingestion store backed by PostgreSQL.
func NewPostgreSQLIngestionStore(pool *pgxpool.Pool) (*PostgreSQLIngestionStore, error) {
	if pool == nil {
		return nil, fmt.Errorf("PostgreSQL pool is required")
	}
	return &PostgreSQLIngestionStore{pool: pool}, nil
}

// StoreMetricAndEvent atomically upserts a metric and inserts its matching immutable event.
func (s *PostgreSQLIngestionStore) StoreMetricAndEvent(ctx context.Context, metrics agent.Metrics, event eventstore.NewEvent) error {
	if err := event.Validate(); err != nil {
		return fmt.Errorf("validate metric event: %w", err)
	}
	disks, err := json.Marshal(metrics.Disks)
	if err != nil {
		return fmt.Errorf("marshal disk usage: %w", err)
	}
	gpus, err := json.Marshal(metrics.GPUs)
	if err != nil {
		return fmt.Errorf("marshal GPU usage: %w", err)
	}
	if metrics.GPUs == nil {
		gpus = []byte("[]")
	}
	var cpuUsage any
	var memoryTotal, memoryUsed, memoryAvailable, memoryPercent any
	if metrics.CPUUsagePercent != nil {
		cpuUsage = *metrics.CPUUsagePercent
	}
	if metrics.Memory != nil {
		memoryTotal = int64(metrics.Memory.TotalBytes)
		memoryUsed = int64(metrics.Memory.UsedBytes)
		memoryAvailable = int64(metrics.Memory.AvailableBytes)
		memoryPercent = metrics.Memory.UsedPercent
	}
	metricPayload, err := json.Marshal(metrics)
	if err != nil {
		return fmt.Errorf("marshal metric event: %w", err)
	}
	expectedKey := "metrics:" + metrics.Hostname + ":" + metrics.Timestamp.UTC().Format(time.RFC3339Nano)
	if event.Key != expectedKey || event.Type != "infrastructure.metrics.collected" || event.SubjectType != "host" ||
		event.SubjectID != metrics.Hostname || !event.OccurredAt.Equal(metrics.Timestamp.UTC()) || !bytes.Equal(event.Payload, metricPayload) {
		return fmt.Errorf("metric event does not match submitted metric")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin metric ingestion transaction: %w", err)
	}
	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.Background(), rollbackTimeout)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	_, err = tx.Exec(ctx, `
		INSERT INTO infrastructure_metrics (
			hostname, operating_system, uptime_seconds, collected_at, cpu_usage_percent,
			memory_total_bytes, memory_used_bytes, memory_available_bytes, memory_used_percent, disks, gpus
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (hostname, collected_at) DO UPDATE SET
			operating_system = EXCLUDED.operating_system,
			uptime_seconds = EXCLUDED.uptime_seconds,
			cpu_usage_percent = EXCLUDED.cpu_usage_percent,
			memory_total_bytes = EXCLUDED.memory_total_bytes,
			memory_used_bytes = EXCLUDED.memory_used_bytes,
			memory_available_bytes = EXCLUDED.memory_available_bytes,
			memory_used_percent = EXCLUDED.memory_used_percent,
			disks = EXCLUDED.disks,
			gpus = EXCLUDED.gpus`,
		metrics.Hostname,
		metrics.OS,
		int64(metrics.UptimeSeconds),
		metrics.Timestamp,
		cpuUsage,
		memoryTotal,
		memoryUsed,
		memoryAvailable,
		memoryPercent,
		disks,
		gpus,
	)
	if err != nil {
		return fmt.Errorf("upsert infrastructure metrics: %w", err)
	}

	var insertedKey string
	err = tx.QueryRow(ctx, `
		INSERT INTO infrastructure_events (
			event_key, event_type, subject_type, subject_id, occurred_at, payload
		) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (event_key) DO NOTHING
		RETURNING event_key`,
		event.Key,
		event.Type,
		event.SubjectType,
		event.SubjectID,
		event.OccurredAt,
		event.Payload,
	).Scan(&insertedKey)
	if err != nil && err != pgx.ErrNoRows {
		return fmt.Errorf("insert infrastructure event: %w", err)
	}
	if err == pgx.ErrNoRows {
		var matches bool
		err = tx.QueryRow(ctx, `
			SELECT event_type = $2 AND subject_type = $3 AND subject_id = $4
				AND occurred_at = $5 AND payload = $6::jsonb
			FROM infrastructure_events WHERE event_key = $1`,
			event.Key, event.Type, event.SubjectType, event.SubjectID, event.OccurredAt, event.Payload,
		).Scan(&matches)
		if err != nil {
			return fmt.Errorf("check duplicate metric event: %w", err)
		}
		if !matches {
			return fmt.Errorf("metric event key conflicts with different immutable data")
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit metric ingestion transaction: %w", err)
	}
	return nil
}
