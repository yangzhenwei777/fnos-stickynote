package sync

import (
	"testing"
	"time"

	"stickynote/database"
)

// TestPushMoveAndPinPreserveUpdatedAt v2.7.8 回归：
// 桌面端推送「仅移动文件夹」或「仅置顶/取消置顶」的 UPDATE 时，服务端不得刷新 updated_at，
// 且 ACK 返回标准 19 位 UTC 时间格式，pinned_at 亦以标准格式落库（不带 " +0000 UTC" 后缀）。
func TestPushMoveAndPinPreserveUpdatedAt(t *testing.T) {
	r := setupSyncDB(t)
	newFolder(t, "归档", "f-arch-ts")

	if res := doPush(t, r, "d1", createOp("op-c1", "s-keep-ts", "旧笔记")); res[0].Code != CodeAcked {
		t.Fatalf("create: %+v", res)
	}
	if res := doPush(t, r, "d1", createOp("op-c2", "s-newer-ts", "新笔记")); len(res) != 1 || res[0].Code != CodeAcked {
		t.Fatalf("create2: %+v", res)
	}

	const oldTS = "2026-01-10 08:00:00"
	if _, err := database.DB.Exec(`UPDATE notes SET created_at = ?, updated_at = ? WHERE sync_id = 's-keep-ts'`, oldTS, oldTS); err != nil {
		t.Fatal(err)
	}

	var title, content, tags string
	var base int64
	if err := database.DB.QueryRow(`SELECT title, content, tags, version FROM notes WHERE sync_id = 's-keep-ts'`).
		Scan(&title, &content, &tags, &base); err != nil {
		t.Fatal(err)
	}

	// 1) 仅移动文件夹：updated_at 必须保持 oldTS
	res := doPush(t, r, "d1", PushOp{
		OpID: "op-move-only", EntityType: "NOTE", EntitySyncID: "s-keep-ts", Operation: "UPDATE", BaseVersion: &base,
		Payload: mustJSON(noteP{
			"sync_id": "s-keep-ts", "title": title, "content": content, "tags": tags,
			"folder_sync_id": "f-arch-ts",
		}),
	})
	if res[0].Code != CodeAcked {
		t.Fatalf("move push failed: %+v", res[0])
	}
	if res[0].UpdatedAt != oldTS {
		t.Fatalf("move ACK updated_at = %q, want %q", res[0].UpdatedAt, oldTS)
	}
	var rawUpd string
	if err := database.DB.QueryRow(`SELECT CAST(updated_at AS TEXT) FROM notes WHERE sync_id = 's-keep-ts'`).Scan(&rawUpd); err != nil {
		t.Fatal(err)
	}
	if rawUpd != oldTS {
		t.Fatalf("move mutated server updated_at: got %q want %q", rawUpd, oldTS)
	}

	// 2) 仅置顶：updated_at 仍保持 oldTS，且 pinned_at 为 19 位标准 UTC 文本
	base = res[0].ServerVersion
	pinTime := time.Date(2026, 12, 24, 2, 15, 30, 123456000, time.UTC)
	res = doPush(t, r, "d1", PushOp{
		OpID: "op-pin-only", EntityType: "NOTE", EntitySyncID: "s-keep-ts", Operation: "UPDATE", BaseVersion: &base,
		Payload: mustJSON(noteP{
			"sync_id": "s-keep-ts", "title": title, "content": content, "tags": tags,
			"folder_sync_id": "f-arch-ts",
			"is_pinned":      true,
			"pinned_at":      pinTime,
		}),
	})
	if res[0].Code != CodeAcked {
		t.Fatalf("pin push failed: %+v", res[0])
	}
	if res[0].UpdatedAt != oldTS {
		t.Fatalf("pin ACK updated_at = %q, want %q", res[0].UpdatedAt, oldTS)
	}
	var rawPin string
	if err := database.DB.QueryRow(`SELECT CAST(updated_at AS TEXT), CAST(pinned_at AS TEXT) FROM notes WHERE sync_id = 's-keep-ts'`).
		Scan(&rawUpd, &rawPin); err != nil {
		t.Fatal(err)
	}
	if rawUpd != oldTS {
		t.Fatalf("pin mutated server updated_at: got %q want %q", rawUpd, oldTS)
	}
	if rawPin != "2026-12-24 02:15:30" {
		t.Fatalf("pinned_at raw format = %q, want canonical 19-char UTC", rawPin)
	}

	// 3) 修改正文：updated_at 必须刷新且返回 19 位标准 UTC 文本
	base = res[0].ServerVersion
	res = doPush(t, r, "d1", PushOp{
		OpID: "op-edit-body", EntityType: "NOTE", EntitySyncID: "s-keep-ts", Operation: "UPDATE", BaseVersion: &base,
		Payload: mustJSON(noteP{
			"sync_id": "s-keep-ts", "title": "旧笔记（已编辑）", "content": content, "tags": tags,
			"folder_sync_id": "f-arch-ts",
			"is_pinned":      true,
			"pinned_at":      pinTime,
		}),
	})
	if res[0].Code != CodeAcked {
		t.Fatalf("edit push failed: %+v", res[0])
	}
	if res[0].UpdatedAt == oldTS || len(res[0].UpdatedAt) != 19 {
		t.Fatalf("edit ACK updated_at = %q, want refreshed 19-char UTC", res[0].UpdatedAt)
	}
}
