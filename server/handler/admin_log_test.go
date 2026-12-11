package handler

import (
	"encoding/json"
	"net/http"
	"testing"

	"stickynote/model"
)

func TestClearAdminLogsHandler(t *testing.T) {
	cleanup := setupNoteDB(t)
	defer cleanup()

	model.LogAdminAction(1, "admin", "修改配置", "site_title", "", "127.0.0.1")
	model.LogAdminAction(1, "admin", "创建用户", "alice", "", "127.0.0.1")

	c, w := newNoteContext("DELETE", "/api/logs", "")
	c.Set("userID", int64(1))
	c.Set("username", "admin")
	ClearAdminLogs(c)

	if w.Code != http.StatusOK {
		t.Fatalf("ClearAdminLogs expected 200, got %d body=%s", w.Code, w.Body.String())
	}

	var resp struct {
		Message string `json:"message"`
		Deleted int64  `json:"deleted"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if resp.Deleted != 2 {
		t.Fatalf("expected deleted=2, got %d", resp.Deleted)
	}

	// 清空后应保留一条「清除日志」操作记录
	logs, total, err := model.ListAdminLogs(1, 20, "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(logs) != 1 {
		t.Fatalf("expected 1 retained clear log, got total=%d logs=%+v", total, logs)
	}
	if logs[0].Action != "清除日志" || logs[0].Target != "admin_logs" {
		t.Fatalf("unexpected retained log: %+v", logs[0])
	}
}
