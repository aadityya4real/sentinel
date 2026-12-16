package storage

import (
	"testing"
)

func TestNewPostgreSQLAlertStore_NilPool(t *testing.T) {
	_, err := NewPostgreSQLAlertStore(nil)
	if err == nil {
		t.Fatal("expected error when pool is nil, got nil")
	}
}
