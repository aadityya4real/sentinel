package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
	"github.com/aadityya4real/sentinel/backend/internal/dashboard"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgreSQLDashboardRepository serves dashboard read queries from PostgreSQL.
type PostgreSQLDashboardRepository struct {
	pool              *pgxpool.Pool
	excludedHostnames []string
}

// NewPostgreSQLDashboardRepository creates a dashboard repository backed by the supplied pool.
func NewPostgreSQLDashboardRepository(pool *pgxpool.Pool, excludedHostnames ...string) (*PostgreSQLDashboardRepository, error) {
	if pool == nil {
		return nil, fmt.Errorf("PostgreSQL pool is required")
	}

	seen := make(map[string]struct{}, len(excludedHostnames))
	normalizedHostnames := make([]string, 0, len(excludedHostnames))
	for _, hostname := range excludedHostnames {
		hostname = strings.ToLower(strings.TrimSpace(hostname))
		if hostname == "" {
			continue
		}
		if _, exists := seen[hostname]; exists {
			continue
		}
		seen[hostname] = struct{}{}
		normalizedHostnames = append(normalizedHostnames, hostname)
	}

	return &PostgreSQLDashboardRepository{pool: pool, excludedHostnames: normalizedHostnames}, nil
}

// Overview returns fleet-level aggregates calculated from each host's latest metric event.
func (r *PostgreSQLDashboardRepository) Overview(ctx context.Context, activeSince time.Time) (dashboard.Overview, error) {
	var overview dashboard.Overview
	var averageCPU, averageMemory pgtype.Float8
	err := r.pool.QueryRow(ctx, `
		WITH latest_metrics AS (
			SELECT DISTINCT ON (hostname)
				hostname, collected_at, cpu_usage_percent, memory_used_percent
			FROM infrastructure_metrics
			WHERE NOT (lower(hostname) = ANY($2::text[]))
			ORDER BY hostname, collected_at DESC
		)
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE collected_at >= $1),
			AVG(cpu_usage_percent),
			AVG(memory_used_percent),
			MAX(collected_at)
		FROM latest_metrics`, activeSince, r.excludedHostnames).Scan(
		&overview.TotalHosts,
		&overview.ActiveHosts,
		&averageCPU,
		&averageMemory,
		&overview.LatestMetricAt,
	)
	if err != nil {
		return dashboard.Overview{}, fmt.Errorf("query dashboard overview: %w", err)
	}
	if averageCPU.Valid {
		value := averageCPU.Float64
		overview.AverageCPUUsagePercent = &value
	}
	if averageMemory.Valid {
		value := averageMemory.Float64
		overview.AverageMemoryUsagePercent = &value
	}

	return overview, nil
}

// LatestHosts returns each host's latest metric event, ordered by collection time.
func (r *PostgreSQLDashboardRepository) LatestHosts(ctx context.Context, limit int) ([]agent.Metrics, error) {
	rows, err := r.pool.Query(ctx, `
		WITH latest_metrics AS (
			SELECT DISTINCT ON (hostname)
				hostname, operating_system, uptime_seconds, collected_at, cpu_usage_percent,
				memory_total_bytes, memory_used_bytes, memory_available_bytes, memory_used_percent, disks, gpus
			FROM infrastructure_metrics
			WHERE NOT (lower(hostname) = ANY($1::text[]))
			ORDER BY hostname, collected_at DESC
		)
		SELECT hostname, operating_system, uptime_seconds, collected_at, cpu_usage_percent,
			memory_total_bytes, memory_used_bytes, memory_available_bytes, memory_used_percent, disks, gpus
		FROM latest_metrics
		ORDER BY collected_at DESC, hostname ASC
		LIMIT $2`, r.excludedHostnames, limit)
	if err != nil {
		return nil, fmt.Errorf("query latest host metrics: %w", err)
	}
	defer rows.Close()

	return collectMetrics(rows)
}

// History returns metric events for one host in ascending collection-time order.
func (r *PostgreSQLDashboardRepository) History(ctx context.Context, hostname string, from, to time.Time, limit int) ([]agent.Metrics, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT hostname, operating_system, uptime_seconds, collected_at, cpu_usage_percent,
			memory_total_bytes, memory_used_bytes, memory_available_bytes, memory_used_percent, disks, gpus
		FROM infrastructure_metrics
		WHERE hostname = $1 AND collected_at >= $2 AND collected_at <= $3
		ORDER BY collected_at ASC
		LIMIT $4`, hostname, from, to, limit)
	if err != nil {
		return nil, fmt.Errorf("query host metric history: %w", err)
	}
	defer rows.Close()

	return collectMetrics(rows)
}

func collectMetrics(rows pgx.Rows) ([]agent.Metrics, error) {
	metrics := make([]agent.Metrics, 0)
	for rows.Next() {
		metric, err := scanMetric(rows)
		if err != nil {
			return nil, err
		}
		metrics = append(metrics, metric)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate metric rows: %w", err)
	}

	return metrics, nil
}

func scanMetric(row pgx.Row) (agent.Metrics, error) {
	var metric agent.Metrics
	var disks, gpus []byte
	var uptimeSeconds int64
	var cpuUsage pgtype.Float8
	var memoryTotal, memoryUsed, memoryAvailable pgtype.Int8
	var memoryPercent pgtype.Float8
	if err := row.Scan(
		&metric.Hostname,
		&metric.OS,
		&uptimeSeconds,
		&metric.Timestamp,
		&cpuUsage,
		&memoryTotal,
		&memoryUsed,
		&memoryAvailable,
		&memoryPercent,
		&disks,
		&gpus,
	); err != nil {
		return agent.Metrics{}, fmt.Errorf("scan metric row: %w", err)
	}
	if err := json.Unmarshal(disks, &metric.Disks); err != nil {
		return agent.Metrics{}, fmt.Errorf("decode disk usage: %w", err)
	}
	if err := json.Unmarshal(gpus, &metric.GPUs); err != nil {
		return agent.Metrics{}, fmt.Errorf("decode GPU usage: %w", err)
	}

	metric.UptimeSeconds = uint64(uptimeSeconds)
	if err := assignOptionalSystemMetrics(&metric, cpuUsage, memoryTotal, memoryUsed, memoryAvailable, memoryPercent); err != nil {
		return agent.Metrics{}, err
	}
	return metric, nil
}

func assignOptionalSystemMetrics(metric *agent.Metrics, cpuUsage pgtype.Float8, memoryTotal, memoryUsed, memoryAvailable pgtype.Int8, memoryPercent pgtype.Float8) error {
	if cpuUsage.Valid {
		value := cpuUsage.Float64
		metric.CPUUsagePercent = &value
	}
	memoryFields := []bool{memoryTotal.Valid, memoryUsed.Valid, memoryAvailable.Valid, memoryPercent.Valid}
	validMemoryFields := 0
	for _, valid := range memoryFields {
		if valid {
			validMemoryFields++
		}
	}
	if validMemoryFields != 0 && validMemoryFields != len(memoryFields) {
		return fmt.Errorf("stored memory section is only partially populated")
	}
	if validMemoryFields == len(memoryFields) {
		metric.Memory = &agent.MemoryUsage{
			TotalBytes:     uint64(memoryTotal.Int64),
			UsedBytes:      uint64(memoryUsed.Int64),
			AvailableBytes: uint64(memoryAvailable.Int64),
			UsedPercent:    memoryPercent.Float64,
		}
	}
	return nil
}
