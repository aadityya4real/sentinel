package database

import (
	"context"
	"strings"
	"testing"
)

func TestNewDoesNotExposeConnectionStringWhenParsingFails(t *testing.T) {
	const marker = "audit-only-secret-marker"
	_, err := New(context.Background(), "postgres://sentinel:"+marker+"%zz@localhost/sentinel")
	if err == nil {
		t.Fatal("New() error = nil, want invalid connection string error")
	}
	if strings.Contains(err.Error(), marker) {
		t.Fatal("PostgreSQL parse error exposed connection-string credentials")
	}
}
