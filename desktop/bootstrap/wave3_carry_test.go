package bootstrap

import (
	"database/sql"
	"path/filepath"
	"testing"

	"stickynote-desktop/synclocal"
	"stickynote/database"

	_ "modernc.org/sqlite"
)

func TestCarryOverOutbox_RemapsFolderIDAndCarriesRelations(t *testing.T) {
	oldPath := filepath.Join(t.TempDir(), "old.db")
	newPath := filepath.Join(t.TempDir(), "new.db")

	if err := database.Init(oldPath, "2.6.7"); err != nil {
		t.Fatalf("init old: %v", err)
	}
	database.Close()
	if err := database.Init(newPath, "2.6.7"); err != nil {
		t.Fatalf("init new: %v", err)
	}
	database.Close()

	oldDB, err := sql.Open("sqlite", oldPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open old: %v", err)
	}
	defer oldDB.Close()
	newDB, err := sql.Open("sqlite", newPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open new: %v", err)
	}
	defer newDB.Close()
	if err := synclocal.EnsureTables(oldDB); err != nil {
		t.Fatal(err)
	}
	if err := synclocal.EnsureTables(newDB); err != nil {
		t.Fatal(err)
	}

	// Ensure user id=1 exists in both.
	_, _ = oldDB.Exec(`INSERT OR IGNORE INTO users (id, username, password_hash, role) VALUES (1, 'u1', '', 'user')`)
	_, _ = newDB.Exec(`INSERT OR IGNORE INTO users (id, username, password_hash, role) VALUES (1, 'u1', '', 'user')`)

	// In oldDB: folder id=5 (sync_id='f-sync-1', is_encrypted=1).
	// In newDB: same folder already exists at id=9 (different local PK!).
	_, err = oldDB.Exec(`INSERT INTO note_folders (id, user_id, name, sort_order, sync_id, version, is_encrypted, encrypt_password_hash)
		VALUES (5, 1, 'F1', 1, 'f-sync-1', 1, 1, 'fhash')`)
	if err != nil {
		t.Fatalf("seed old folder: %v", err)
	}
	_, err = newDB.Exec(`INSERT INTO note_folders (id, user_id, name, sort_order, sync_id, version, is_encrypted, encrypt_password_hash)
		VALUES (9, 1, 'F1', 1, 'f-sync-1', 1, 1, 'fhash')`)
	if err != nil {
		t.Fatalf("seed new folder: %v", err)
	}

	// Unpushed note in oldDB referencing old folder id=5, plus tag & attachment relation.
	res, err := oldDB.Exec(`INSERT INTO notes (user_id, title, content, content_text, tags, folder_id, sync_id, version)
		VALUES (1, 'OfflineNote', '<p>hi</p>', 'hi', 'work', 5, 'n-sync-1', 1)`)
	if err != nil {
		t.Fatalf("seed old note: %v", err)
	}
	oldNoteID, _ := res.LastInsertId()
	_, _ = oldDB.Exec(`INSERT INTO note_tags (note_id, tag) VALUES (?, 'work')`, oldNoteID)
	_, _ = oldDB.Exec(`INSERT INTO note_uploads (note_id, filename) VALUES (?, 'a1.png')`, oldNoteID)
	_, err = oldDB.Exec(`INSERT INTO sync_outbox (op_id, entity_type, entity_sync_id, operation, base_version, payload, status)
		VALUES ('op-n1', 'NOTE', 'n-sync-1', 'CREATE', NULL, '{"sync_id":"n-sync-1","title":"OfflineNote"}', 'PENDING')`)
	if err != nil {
		t.Fatalf("seed outbox: %v", err)
	}

	carried, conflicts, dropped, err := CarryOverOutbox(oldDB, newDB)
	if err != nil || carried != 1 || conflicts != 0 || dropped != 0 {
		t.Fatalf("CarryOverOutbox: carried=%d conflicts=%d dropped=%d err=%v", carried, conflicts, dropped, err)
	}

	var newNoteID, mappedFID int64
	if err := newDB.QueryRow(`SELECT id, folder_id FROM notes WHERE sync_id='n-sync-1'`).Scan(&newNoteID, &mappedFID); err != nil {
		t.Fatalf("query carried note: %v", err)
	}
	if mappedFID != 9 {
		t.Fatalf("expected remapped folder_id=9, got %d", mappedFID)
	}
	var tagCnt, upCnt int
	_ = newDB.QueryRow(`SELECT COUNT(*) FROM note_tags WHERE note_id=? AND tag='work'`, newNoteID).Scan(&tagCnt)
	_ = newDB.QueryRow(`SELECT COUNT(*) FROM note_uploads WHERE note_id=? AND filename='a1.png'`, newNoteID).Scan(&upCnt)
	if tagCnt != 1 || upCnt != 1 {
		t.Fatalf("expected carried note_tags=1 note_uploads=1, got %d / %d", tagCnt, upCnt)
	}
}
