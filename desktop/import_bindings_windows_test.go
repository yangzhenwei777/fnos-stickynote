//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"stickynote/database"
	"stickynote/model"
)

func stubOpenDialog(t *testing.T, path string, err error) {
	t.Helper()
	orig := openFileDialog
	openFileDialog = func(context.Context, wailsRuntime.OpenDialogOptions) (string, error) {
		return path, err
	}
	t.Cleanup(func() { openFileDialog = orig })
}

func TestPickAndImportNoteCancelAndSuccess(t *testing.T) {
	ls, _ := bootWithLogin(t)
	ls.ctx = context.Background()

	// 1) 取消（空路径）→ 返回 cancelled=true，不报错
	stubOpenDialog(t, "", nil)
	res, err := ls.PickAndImportNote(nil)
	if err != nil {
		t.Fatalf("cancel should not error: %v", err)
	}
	if res["cancelled"] != true {
		t.Fatalf("expected cancelled=true, got %#v", res)
	}

	// 2) 选择有效 .md 文件并指定目标文件夹 → 导入成功并落入该文件夹
	f, err := ls.CreateFolder("导入目标夹")
	if err != nil || f == nil || f.ID == nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	mdPath := filepath.Join(t.TempDir(), "native-import.md")
	if err := os.WriteFile(mdPath, []byte("# 原生导入测试\n\n正文内容"), 0600); err != nil {
		t.Fatalf("write md: %v", err)
	}
	stubOpenDialog(t, mdPath, nil)
	res2, err := ls.PickAndImportNote(f.ID)
	if err != nil {
		t.Fatalf("PickAndImportNote: %v", err)
	}
	if res2["cancelled"] != false {
		t.Fatalf("expected cancelled=false, got %#v", res2)
	}
	n, ok := res2["note"].(*model.Note)
	if !ok || n == nil || n.ID <= 0 || n.Title != "native-import" {
		t.Fatalf("unexpected imported note: %#v", res2["note"])
	}
	if n.FolderID == nil || *n.FolderID != *f.ID {
		t.Fatalf("expected folder_id=%d, got %v", *f.ID, n.FolderID)
	}
}

func TestPickAndUploadImageCancelAndPNG(t *testing.T) {
	ls, _ := bootWithLogin(t)
	ls.ctx = context.Background()

	stubOpenDialog(t, "", nil)
	res, err := ls.PickAndUploadImage()
	if err != nil || res["cancelled"] != true {
		t.Fatalf("cancel image expected cancelled=true, got %#v err=%v", res, err)
	}

	// 1x1 合法 PNG 魔数与最小文件头
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
		0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
		0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
		0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
		0x42, 0x60, 0x82,
	}
	imgPath := filepath.Join(t.TempDir(), "tiny.png")
	if err := os.WriteFile(imgPath, pngBytes, 0600); err != nil {
		t.Fatalf("write png: %v", err)
	}
	stubOpenDialog(t, imgPath, nil)
	res2, err := ls.PickAndUploadImage()
	if err != nil {
		t.Fatalf("PickAndUploadImage: %v", err)
	}
	if res2["cancelled"] != false || res2["url"] == "" {
		t.Fatalf("unexpected image upload result: %#v", res2)
	}

	// v2.7.5：原生选图支持动态 GIF 且字节零失真
	gifBytes := makeDesktopAnimGIF(t)
	gifPath := filepath.Join(t.TempDir(), "anim.gif")
	if err := os.WriteFile(gifPath, gifBytes, 0600); err != nil {
		t.Fatal(err)
	}
	stubOpenDialog(t, gifPath, nil)
	res3, err := ls.PickAndUploadImage()
	if err != nil || res3["cancelled"] != false || !strings.HasSuffix(res3["url"].(string), ".gif") {
		t.Fatalf("PickAndUploadImage gif failed: %#v err=%v", res3, err)
	}
	saved, err := os.ReadFile(filepath.Join(ls.uploader.Dir, res3["filename"].(string)))
	if err != nil || !bytes.Equal(saved, gifBytes) {
		t.Fatalf("uploaded gif bytes corrupted")
	}
}

func TestPickAndImportNote_EmbeddedBase64Images(t *testing.T) {
	ls, _ := bootWithLogin(t)
	ls.ctx = context.Background()

	gifBytes := makeDesktopAnimGIF(t)
	md := "# 桌面带图导入\n\n![动图](data:image/gif;base64," + base64.StdEncoding.EncodeToString(gifBytes) + ")\n"
	mdPath := filepath.Join(t.TempDir(), "with-gif.md")
	if err := os.WriteFile(mdPath, []byte(md), 0600); err != nil {
		t.Fatal(err)
	}
	stubOpenDialog(t, mdPath, nil)
	res, err := ls.PickAndImportNote(nil)
	if err != nil {
		t.Fatalf("PickAndImportNote with embedded gif: %v", err)
	}
	if res["imported_images"] != 1 || res["skipped_images"] != 0 {
		t.Fatalf("unexpected image stats: %#v", res)
	}
	n := res["note"].(*model.Note)
	if !strings.Contains(n.Content, "/uploads/") || !strings.Contains(n.Content, ".gif") {
		t.Fatalf("imported note should reference /uploads/*.gif, got: %s", n.Content)
	}
	// 确认已写入 sync_attachment_journal（供同步预传）
	var jcnt int
	if err := database.DB.QueryRow("SELECT COUNT(*) FROM sync_attachment_journal WHERE status = 'LOCAL'").Scan(&jcnt); err != nil || jcnt != 1 {
		t.Fatalf("sync_attachment_journal should have 1 LOCAL row, got cnt=%d err=%v", jcnt, err)
	}
}
