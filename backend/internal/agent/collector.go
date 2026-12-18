package agent

import (
	"context"
	"strings"
)

// Collector produces a point-in-time host metrics snapshot.
type Collector interface {
	Collect(ctx context.Context) (Metrics, error)
}

// CollectorFailure identifies an unavailable metric source while preserving
// readings from other collectors in the same host snapshot.
type CollectorFailure struct {
	Component string
	Err       error
}

// CollectionError reports one or more independent failures from a collection
// cycle. Metrics may still contain valid readings when NoMetrics is false.
type CollectionError struct {
	Failures  []CollectorFailure
	NoMetrics bool
}

func (e *CollectionError) Error() string {
	parts := make([]string, 0, len(e.Failures)+1)
	for _, failure := range e.Failures {
		parts = append(parts, failure.Component+": "+failure.Err.Error())
	}
	if e.NoMetrics {
		parts = append(parts, "no hardware readings were available")
	}
	return "metric collection incomplete: " + strings.Join(parts, "; ")
}

func (e *CollectionError) Unwrap() []error {
	result := make([]error, 0, len(e.Failures))
	for _, failure := range e.Failures {
		result = append(result, failure.Err)
	}
	return result
}

func newCollectionError(failures []CollectorFailure, noMetrics bool) error {
	if len(failures) == 0 && !noMetrics {
		return nil
	}
	return &CollectionError{Failures: failures, NoMetrics: noMetrics}
}
