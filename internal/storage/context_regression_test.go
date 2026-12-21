package storage

import (
	"context"
	"errors"
	"testing"
)

func TestCancelledBatchDoesNotPersistPartialRecords(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.DB.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = s.PutBatchContext(ctx, []Record{{Kind: "experiment", ID: "cancelled", Body: "uncommitted"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled transaction returned %v", err)
	}
	rows, err := s.List("experiment")
	if err != nil || len(rows) != 0 {
		t.Fatalf("cancelled transaction left data: %v %v", rows, err)
	}
	if err = s.Put("experiment", "next", "normal write"); err != nil {
		t.Fatalf("cancellation broke subsequent storage: %v", err)
	}
}
