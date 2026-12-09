package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"stickynote/model"
)

func newServeUploadContext(name string, userID int64, role string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/uploads/"+name, nil)
	c.Params = gin.Params{{Key: "name", Value: name}}
	if userID > 0 {
		c.Set("userID", userID)
	}
	if role != "" {
		c.Set("role", role)
	}
	return c, w
}

// TestServeUpload_X12LowercaseDriveAndAccessControl 锁定 Wave 3 W3-B1 / X12 修复与归属隔离：
//   - Windows 小写盘符 uploadDir 下合法附件返回 200（不再因盘符大小写差异误判路径逃逸 404）；
//   - 本人/管理员可读，非本人与孤儿文件 fail-closed 返回 404；
//   - 路径分隔符穿越与符号链接文件一律 404 拒绝。
func TestServeUpload_X12LowercaseDriveAndAccessControl(t *testing.T) {
	cleanup := setupNoteDB(t)
	defer cleanup()

	if _, err := model.RegisterUser("u1", "Passw0rd!2026", "q", "a"); err != nil {
		t.Fatalf("register u1: %v", err)
	}
	if _, err := model.RegisterUser("u2", "Passw0rd!2026", "q", "a"); err != nil {
		t.Fatalf("register u2: %v", err)
	}

	dir := t.TempDir()
	oldDir := uploadDir
	defer func() { uploadDir = oldDir }()

	payload := []byte("fake-png-bytes-x12")
	const fname = "x12-sample.png"
	if err := os.WriteFile(filepath.Join(dir, fname), payload, 0600); err != nil {
		t.Fatalf("write upload file: %v", err)
	}
	if err := model.RecordUpload(fname, 1, int64(len(payload))); err != nil {
		t.Fatalf("record upload: %v", err)
	}

	// X12 核心回归点：Windows 下传入小写盘符（如 c:\...）不得被路径逃逸检查误拒。
	testDir := dir
	if runtime.GOOS == "windows" && len(dir) >= 2 && dir[1] == ':' {
		testDir = strings.ToLower(dir[:1]) + dir[1:]
	}
	SetUploadDir(testDir)

	// 1) 本人读取 → 200 + 原文一致
	c, w := newServeUploadContext(fname, 1, "user")
	ServeUpload(c)
	if w.Code != http.StatusOK {
		t.Fatalf("owner read with uploadDir=%q want 200, got %d body=%s", testDir, w.Code, w.Body.String())
	}
	if !bytes.Equal(w.Body.Bytes(), payload) {
		t.Fatalf("body mismatch: got %q want %q", w.Body.Bytes(), payload)
	}

	// 2) 非本人普通用户 → 404
	c, w = newServeUploadContext(fname, 2, "user")
	ServeUpload(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("non-owner want 404, got %d", w.Code)
	}

	// 3) 管理员跨用户排查 → 200
	c, w = newServeUploadContext(fname, 2, "admin")
	ServeUpload(c)
	if w.Code != http.StatusOK {
		t.Fatalf("admin read want 200, got %d", w.Code)
	}

	// 4) 无 uploads 归属记录的孤儿文件 → 普通用户 fail-closed 404
	const orphan = "orphan.png"
	if err := os.WriteFile(filepath.Join(dir, orphan), []byte("orphan"), 0600); err != nil {
		t.Fatalf("write orphan: %v", err)
	}
	c, w = newServeUploadContext(orphan, 1, "user")
	ServeUpload(c)
	if w.Code != http.StatusNotFound {
		t.Fatalf("orphan file want 404, got %d", w.Code)
	}

	// 5) 路径穿越参数 → 404
	for _, bad := range []string{"../secret.txt", "sub/a.png", `sub\a.png`, "..", "."} {
		c, w = newServeUploadContext(bad, 1, "admin")
		ServeUpload(c)
		if w.Code != http.StatusNotFound {
			t.Fatalf("traversal name %q want 404, got %d", bad, w.Code)
		}
	}

	// 6) 符号链接文件拒绝（若当前 Windows 权限支持建 symlink）
	outside := filepath.Join(t.TempDir(), "secret.txt")
	_ = os.WriteFile(outside, []byte("top-secret"), 0600)
	sym := filepath.Join(dir, "evil-link.png")
	if err := os.Symlink(outside, sym); err == nil {
		_ = model.RecordUpload("evil-link.png", 1, 10)
		c, w = newServeUploadContext("evil-link.png", 1, "admin")
		ServeUpload(c)
		if w.Code != http.StatusNotFound {
			t.Fatalf("symlink file want 404, got %d", w.Code)
		}
	}
}
