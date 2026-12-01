package synclocal

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestBuildBatch_ExcludesSendingAndConflictEntities(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "batch_w3.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := EnsureTables(db); err != nil {
		t.Fatalf("EnsureTables: %v", err)
	}

	// Entity A has CREATE=CONFLICT and trailing UPDATE=PENDING -> must be skipped!
	_, err = db.Exec(`INSERT INTO sync_outbox (op_id, entity_type, entity_sync_id, operation, base_version, payload, status) VALUES
		('op-a-1', 'NOTE', 'sid-a', 'CREATE', NULL, '{"sync_id":"sid-a","title":"A"}', 'CONFLICT'),
		('op-a-2', 'NOTE', 'sid-a', 'UPDATE', 1,    '{"sync_id":"sid-a","title":"A2"}', 'PENDING'),
		('op-b-1', 'NOTE', 'sid-b', 'CREATE', NULL, '{"sync_id":"sid-b","title":"B"}', 'PENDING')`)
	if err != nil {
		t.Fatalf("seed outbox: %v", err)
	}

	w := NewWorker(db, NewClient("http://127.0.0.1:9", "tok", "dev1"))
	b, err := w.buildBatch()
	if err != nil {
		t.Fatalf("buildBatch: %v", err)
	}
	if len(b.ops) != 1 || b.ops[0].EntitySyncID != "sid-b" {
		t.Fatalf("expected only sid-b to be batched (sid-a blocked by CONFLICT), got %+v", b.ops)
	}
}
