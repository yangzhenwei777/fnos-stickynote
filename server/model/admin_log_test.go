package model

import (
	"testing"

	"stickynote/database"
)

func TestAdminLogRetentionAndCleanup(t *testing.T) {
	cleanup := setupQuotaDB(t)
	defer cleanup()

	if got := GetAdminLogRetentionDays(); got != DefaultAdminLogRetentionDays {
		t.Fatalf("default retention=%d want %d", got, DefaultAdminLogRetentionDays)
	}

	// 插入一条 40 天前记录与一条当前记录
	if _, err := database.DB.Exec(
		"INSERT INTO admin_logs (user_id, username, action, target, detail, ip, created_at) VALUES (1, 'admin', '修改配置', 'site_title', '', '127.0.0.1', datetime('now', 'localtime', '-40 days'))",
	); err != nil {
		t.Fatal(err)
	}
	LogAdminAction(1, "admin", "创建用户", "bob", "", "127.0.0.1")

	// 0 = 永久保留，不清理任何记录
	if err := SetConfig("admin_log_retention_days", "0"); err != nil {
		t.Fatal(err)
	}
	if n, err := CleanupExpiredAdminLogsWithConfig(); err != nil || n != 0 {
		t.Fatalf("retention=0 should remove 0, got n=%d err=%v", n, err)
	}

	// 设为 30 天：应清理 40 天前那条，保留最新 1 条
	if err := SetConfig("admin_log_retention_days", "30"); err != nil {
		t.Fatal(err)
	}
	n, err := CleanupExpiredAdminLogsWithConfig()
	if err != nil {
		t.Fatalf("cleanup failed: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 expired log removed, got %d", n)
	}
	logs, total, err := ListAdminLogs(1, 20, "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(logs) != 1 || logs[0].Action != "创建用户" {
		t.Fatalf("unexpected remaining logs: total=%d logs=%+v", total, logs)
	}

	// 清空全部日志
	cleared, err := ClearAdminLogs()
	if err != nil {
		t.Fatalf("ClearAdminLogs failed: %v", err)
	}
	if cleared != 1 {
		t.Fatalf("expected cleared=1, got %d", cleared)
	}
	_, total, err = ListAdminLogs(1, 20, "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if total != 0 {
		t.Fatalf("expected total=0 after clear, got %d", total)
	}
}
