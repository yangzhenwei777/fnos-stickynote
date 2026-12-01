package sync

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"stickynote/database"
	"stickynote/model"
)

func TestSnapshotProjection_NonFirstUserAndZeroLeak(t *testing.T) {
	setupSnapEnv(t)

	// Seed sensitive data for user 1 across non-whitelisted tables.
	pushNoteForUser(t, 1, "11111111222233334444555566667771", "USER1_PRIVATE_TITLE_SECRET")
	_, _ = database.DB.Exec(`INSERT INTO note_history (note_id, user_id, title, content, tags, content_hash, source)
		VALUES (1, 1, 'HIST_SECRET_U1', '<p>SECRET_HISTORY_U1</p>', '', 'h1', 'manual')`)
	_, _ = database.DB.Exec(`INSERT INTO admin_logs (user_id, username, action, target, detail, ip)
		VALUES (1, 'u1', 'login', 'u1', 'ADMIN_LOG_SECRET_U1', '192.0.2.1')`)
	_, _ = database.DB.Exec(`INSERT INTO login_fails (key, count, window_start, locked_until)
		VALUES ('u1|192.0.2.1', 3, 1, 0)`)
	_, _ = database.DB.Exec(`INSERT INTO backup_targets (name, type, url, username, password_enc, enabled)
		VALUES ('nas', 'webdav', 'https://dav.example.test', 'davuser', 'SECRET_WEBDAV_MARKER_U1', 1)`)

	// Seed folder + note for non-first user (user_id = 2) with sensitive credentials on users row.
	_, err := database.DB.Exec(`UPDATE users SET password_hash='HASH_SHOULD_SCRUB', totp_secret='TOTP_SHOULD_SCRUB', totp_enabled=1, refresh_jti='JTI_SHOULD_SCRUB' WHERE id=2`)
	if err != nil {
		t.Fatalf("update user 2: %v", err)
	}
	res, err := database.DB.Exec(`INSERT INTO note_folders (user_id, name, sort_order, sync_id, version) VALUES (2, 'U2Folder', 1, 'ff00112233445566778899aabbccdde2', 1)`)
	if err != nil {
		t.Fatalf("insert folder u2: %v", err)
	}
	fid2, _ := res.LastInsertId()
	_, err = database.DB.Exec(`INSERT INTO notes (user_id, title, content, content_text, folder_id, sync_id, version)
		VALUES (2, 'bob-owned-note', '<p>bob-body</p>', 'bob-body', ?, '22222222333344445555666677778882', 1)`, fid2)
	if err != nil {
		t.Fatalf("insert note u2: %v", err)
	}
	pushNoteForUser(t, 2, "33333333444455556666777788889992", "bob-second-note")

	// Build snapshot for user_id = 2 (previously crashed with FOREIGN KEY constraint failed!).
	snapID := newSnapRow(t, 2, model.SnapshotPending, time.Now().Add(time.Hour))
	if err := BuildSnapshotSync(snapID, 2, "u2"); err != nil {
		t.Fatalf("BuildSnapshotSync for non-first user_id=2 failed: %v", err)
	}
	s, err := model.GetSyncSnapshot(snapID)
	if err != nil || s.Status != model.SnapshotReady {
		t.Fatalf("snapshot not ready: status=%s err=%v (%s)", s.Status, err, s.Error)
	}

	zr, err := zip.OpenReader(s.FilePath)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer zr.Close()

	tmp := filepath.Join(t.TempDir(), "u2_proj.db")
	zf, err := zr.Open("notes.db")
	if err != nil {
		t.Fatalf("open notes.db in zip: %v", err)
	}
	rawBytes, err := io.ReadAll(zf)
	zf.Close()
	if err != nil {
		t.Fatalf("read notes.db: %v", err)
	}
	if err := os.WriteFile(tmp, rawBytes, 0600); err != nil {
		t.Fatalf("write tmp db: %v", err)
	}

	// Raw byte scan: zero freelist / cross-user / credential leakage.
	for _, forbidden := range []string{
		"USER1_PRIVATE_TITLE_SECRET",
		"SECRET_HISTORY_U1",
		"ADMIN_LOG_SECRET_U1",
		"SECRET_WEBDAV_MARKER_U1",
		"HASH_SHOULD_SCRUB",
		"TOTP_SHOULD_SCRUB",
		"JTI_SHOULD_SCRUB",
	} {
		if bytes.Contains(rawBytes, []byte(forbidden)) {
			t.Fatalf("projected notes.db raw bytes leaked forbidden marker %q", forbidden)
		}
	}

	db, err := openReadOnlyDB(tmp)
	if err != nil {
		t.Fatalf("open proj db: %v", err)
	}
	defer db.Close()

	var uid int64
	var ph, ts, rj string
	var te int
	if err := db.QueryRow(`SELECT id, password_hash, totp_secret, totp_enabled, refresh_jti FROM users`).Scan(&uid, &ph, &ts, &te, &rj); err != nil {
		t.Fatalf("query users: %v", err)
	}
	if uid != 1 || ph != "" || ts != "" || te != 0 || rj != "" {
		t.Fatalf("users not projected/scrubbed: id=%d ph=%q ts=%q te=%d rj=%q", uid, ph, ts, te, rj)
	}

	for _, droppedTbl := range []string{"note_history", "note_shares", "refresh_sessions", "backup_targets", "admin_logs", "login_fails"} {
		var cnt int
		_ = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, droppedTbl).Scan(&cnt)
		if cnt != 0 {
			t.Fatalf("non-whitelisted table %q must not exist in projected snapshot", droppedTbl)
		}
	}

	var noteCnt int
	if err := db.QueryRow(`SELECT COUNT(*) FROM notes WHERE user_id = 1`).Scan(&noteCnt); err != nil || noteCnt != 2 {
		t.Fatalf("expected 2 projected notes for user 1, got %d (err=%v)", noteCnt, err)
	}
}

func TestSyncPush_SanitizeQuotaAndEncryptedUpdate(t *testing.T) {
	setupSnapEnv(t)

	// 1) CREATE with XSS + external img must be sanitized.
	sid := "aa11bb22cc33dd44ee55ff6677889900"
	pCreate, _ := json.Marshal(NotePayload{
		SyncID:  sid,
		Title:   "Hello\nWorld\x00",
		Content: `<p>safe</p><script>alert(1)</script><img src="https://evil.example/a.png">`,
	})
	r1 := applyOp(1, "dev1", PushOp{
		OpID:         "op-w2-create-1",
		EntityType:   "NOTE",
		EntitySyncID: sid,
		Operation:    "CREATE",
		Payload:      pCreate,
	})
	if r1.Code != CodeAcked {
		t.Fatalf("expected ACKED, got %+v", r1)
	}
	var gotTitle, gotContent string
	if err := database.DB.QueryRow(`SELECT title, content FROM notes WHERE sync_id=?`, sid).Scan(&gotTitle, &gotContent); err != nil {
		t.Fatalf("query note: %v", err)
	}
	if strings.Contains(gotContent, "<script") || strings.Contains(gotContent, "evil.example") {
		t.Fatalf("sync push did not sanitize content: %q", gotContent)
	}
	if strings.ContainsRune(gotTitle, '\x00') || strings.ContainsRune(gotTitle, '\n') {
		t.Fatalf("sync push did not sanitize title: %q", gotTitle)
	}

	// 2) opCasUpdate must persist encrypted fields.
	v1 := int64(1)
	pEnc, _ := json.Marshal(NotePayload{
		SyncID:              sid,
		Title:               "EncryptedTitle",
		Content:             "<p>ignored-when-encrypted</p>",
		IsEncrypted:         true,
		EncryptPasswordHash: "bcrypt-hash-demo",
		EncryptedContent:    "ciphertext-blob-v1",
	})
	r2 := applyOp(1, "dev1", PushOp{
		OpID:         "op-w2-enc-2",
		EntityType:   "NOTE",
		EntitySyncID: sid,
		Operation:    "UPDATE",
		BaseVersion:  &v1,
		Payload:      pEnc,
	})
	if r2.Code != CodeAcked {
		t.Fatalf("expected ACKED on encrypted update, got %+v", r2)
	}
	var isEnc bool
	var encHash, encBody, plainBody string
	if err := database.DB.QueryRow(`SELECT is_encrypted, encrypt_password_hash, encrypted_content, content FROM notes WHERE sync_id=?`, sid).Scan(&isEnc, &encHash, &encBody, &plainBody); err != nil {
		t.Fatalf("query encrypted cols: %v", err)
	}
	if !isEnc || encHash != "bcrypt-hash-demo" || encBody != "ciphertext-blob-v1" || plainBody != "" {
		t.Fatalf("encrypted fields mismatch: isEnc=%v hash=%q body=%q plain=%q", isEnc, encHash, encBody, plainBody)
	}

	// 3) Content size quota enforced.
	_ = model.SetConfig("max_note_content_kb", "1")
	pBig, _ := json.Marshal(NotePayload{
		SyncID:  "bb11bb22cc33dd44ee55ff6677889901",
		Title:   "Big",
		Content: "<p>" + strings.Repeat("a", 2048) + "</p>",
	})
	rBig := applyOp(1, "dev1", PushOp{
		OpID:         "op-w2-big-3",
		EntityType:   "NOTE",
		EntitySyncID: "bb11bb22cc33dd44ee55ff6677889901",
		Operation:    "CREATE",
		Payload:      pBig,
	})
	if rBig.Code != CodeBatchProtocol {
		t.Fatalf("expected CodeBatchProtocol on oversized push, got %+v", rBig)
	}
	_ = model.SetConfig("max_note_content_kb", "512")

	// 4) Note count quota enforced.
	_ = model.SetConfig("max_notes_per_user", "1")
	pOver, _ := json.Marshal(NotePayload{
		SyncID:  "cc11bb22cc33dd44ee55ff6677889902",
		Title:   "OverQuota",
		Content: "<p>small</p>",
	})
	rOver := applyOp(1, "dev1", PushOp{
		OpID:         "op-w2-quota-4",
		EntityType:   "NOTE",
		EntitySyncID: "cc11bb22cc33dd44ee55ff6677889902",
		Operation:    "CREATE",
		Payload:      pOver,
	})
	if rOver.Code != CodeBatchProtocol {
		t.Fatalf("expected CodeBatchProtocol on quota exceeded, got %+v", rOver)
	}
}
