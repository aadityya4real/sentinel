package storage

import (
	"errors"

	"github.com/aadityya4real/sentinel/backend/internal/alerts"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPostgreSQLAlertStore reserves the persistence boundary for the unfinished
// alert feature. It deliberately returns an error until real persistence is
// implemented; it never reports success or fabricates stored alerts.
func NewPostgreSQLAlertStore(_ *pgxpool.Pool) (alerts.Store, error) {
	return nil, errors.New("PostgreSQL alert persistence is not implemented")
}
