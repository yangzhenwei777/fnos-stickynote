package main

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// TestNormalizeNoteTimestamps v2.7.8 回归：
// 验证启动期时间列清洗能把 modernc.org/sqlite 历史写入的非标准时间文本（含时区/纳秒/RFC3339）
// 幂等归一化为标准 19 位 UTC "YYYY-MM-DD HH:MM:SS"，且二次执行为 0 行无副作用。
func TestNormalizeNoteTimestamps(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "norm.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(2)

	if _, err := db.Exec(`CREATE TABLE notes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT,
		created_at DATETIME,
		updated_at DATETIME,
		pinned_at DATETIME
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO notes (title, created_at, updated_at, pinned_at) VALUES
		('utc_suffix', '2026-12-24 02:30:09 +0000 UTC', '2026-12-24 02:30:09.123456 +0000 UTC', '2026-12-24 02:30:09 +0000 UTC'),
		('cst_offset', '2026-12-24 10:30:09 +0800 CST', '2026-12-24T02:30:09Z', NULL),
		('already_ok', '2026-12-24 02:30:09', '2026-12-24 02:30:09', NULL)`); err != nil {
		t.Fatal(err)
	}

	n, err := normalizeNoteTimestamps(db)
	if err != nil {
		t.Fatalf("normalizeNoteTimestamps: %v", err)
	}
	if n != 2 {
		t.Fatalf("normalized count = %d, want 2", n)
	}

	// 二次执行必须幂等返回 0
	n2, err := normalizeNoteTimestamps(db)
	if err != nil {
		t.Fatalf("second normalizeNoteTimestamps: %v", err)
	}
	if n2 != 0 {
		t.Fatalf("second normalized count = %d, want 0", n2)
	}

	rows, err := db.Query(`SELECT title, CAST(created_at AS TEXT), CAST(updated_at AS TEXT), COALESCE(CAST(pinned_at AS TEXT), '') FROM notes ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var title, ca, ua, pa string
		if err := rows.Scan(&title, &ca, &ua, &pa); err != nil {
			t.Fatal(err)
		}
		if ca != "2026-12-24 02:30:09" || ua != "2026-12-24 02:30:09" {
			t.Fatalf("row %s not normalized: ca=%q ua=%q", title, ca, ua)
		}
		if title == "utc_suffix" && pa != "2026-12-24 02:30:09" {
			t.Fatalf("row %s pinned_at = %q, want 2026-12-24 02:30:09", title, pa)
		}
	}
}
