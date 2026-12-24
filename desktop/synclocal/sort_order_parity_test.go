package synclocal

import (
	"encoding/json"
	"testing"
	"time"

	"stickynote/syncspec"
)

// TestPullCreatePreservesServerTimestampsAndFormat v2.7.8 回归：
// 拉取远端 CREATE 笔记时必须保留服务端 created_at / updated_at（且规范为 19 位 UTC 文本），
// 不得落成桌面端拉取时刻的 CURRENT_TIMESTAMP，避免新拉取的旧笔记插队排到前面。
func TestPullCreatePreservesServerTimestampsAndFormat(t *testing.T) {
	db := newStore(t)
	w := NewWorker(db, &Client{Device: "dev-local"})

	created := time.Date(2026, 5, 1, 9, 30, 0, 0, time.UTC)
	updated := time.Date(2026, 6, 15, 14, 20, 10, 0, time.UTC)
	pinned := time.Date(2026, 7, 1, 8, 0, 5, 987654000, time.UTC)
	isPin := true

	rawPayload, err := json.Marshal(syncspec.NotePayload{
		SyncID:    "n-remote-old",
		Title:     "远端历史笔记",
		Content:   "<p>hello</p>",
		CreatedAt: created,
		UpdatedAt: updated,
		Version:   1,
		IsPinned:  &isPin,
		PinnedAt:  &pinned,
	})
	if err != nil {
		t.Fatal(err)
	}
	sid := "n-remote-old"
	ch := syncspec.ChangeDTO{
		ChangeSeq:     10,
		EntityType:    "NOTE",
		EntitySyncID:  &sid,
		Operation:     "CREATE",
		ServerVersion: 1,
		PayloadKind:   "json",
		Payload:       rawPayload,
		DeviceID:      "web",
	}
	if _, err := w.applyChange(ch, 0); err != nil {
		t.Fatalf("applyChange CREATE: %v", err)
	}

	var rawCA, rawUA, rawPA string
	if err := db.QueryRow(`SELECT CAST(created_at AS TEXT), CAST(updated_at AS TEXT), CAST(pinned_at AS TEXT)
		FROM notes WHERE sync_id = 'n-remote-old'`).Scan(&rawCA, &rawUA, &rawPA); err != nil {
		t.Fatal(err)
	}
	if rawCA != "2026-05-01 09:30:00" {
		t.Fatalf("created_at = %q, want 2026-05-01 09:30:00", rawCA)
	}
	if rawUA != "2026-06-15 14:20:10" {
		t.Fatalf("updated_at = %q, want 2026-06-15 14:20:10", rawUA)
	}
	if rawPA != "2026-07-01 08:00:05" {
		t.Fatalf("pinned_at = %q, want 2026-07-01 08:00:05", rawPA)
	}
}

// TestPushAckAlignsLocalUpdatedAtWithServer v2.7.8 回归：
// 桌面端离线编辑后推送成功，ACK 回写服务端权威 updated_at，确保本地与 Web 端时间戳一致。
func TestPushAckAlignsLocalUpdatedAtWithServer(t *testing.T) {
	ts := newServer(t)
	a := newStore(t)
	b := newStore(t)

	// 设备 A 创建一条旧时间戳的本地笔记并推送
	res, err := a.Exec(`INSERT INTO notes (user_id, title, content, content_text, sync_id, version, created_at, updated_at)
		VALUES (1, '离线笔记', '<p>v1</p>', 'v1', 'n-ack-ts', 0, '2026-02-01 01:00:00', '2026-02-01 01:00:00')`)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	if err := EnqueueNoteOp(a, id, "CREATE"); err != nil {
		t.Fatal(err)
	}
	mustSync(t, a, ts, "dev-A")

	// 设备 B 拉取，比对 A 与 B 的 updated_at 文本必须完全一致（均为 19 位标准 UTC）
	mustSync(t, b, ts, "dev-B")

	var aUpd, bUpd string
	if err := a.QueryRow(`SELECT CAST(updated_at AS TEXT) FROM notes WHERE sync_id = 'n-ack-ts'`).Scan(&aUpd); err != nil {
		t.Fatal(err)
	}
	if err := b.QueryRow(`SELECT CAST(updated_at AS TEXT) FROM notes WHERE sync_id = 'n-ack-ts'`).Scan(&bUpd); err != nil {
		t.Fatal(err)
	}
	if len(aUpd) != 19 || aUpd != bUpd {
		t.Fatalf("A/B updated_at mismatch after sync: A=%q B=%q", aUpd, bUpd)
	}
}
