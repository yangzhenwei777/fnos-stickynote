//go:build windows

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"stickynote/app"
	"stickynote/database"
	"stickynote/model"
)

func TestPickAndUploadAttachments_CancelBatchAndRejects(t *testing.T) {
	ls, _ := bootWithLogin(t)
	ls.ctx = context.Background()

	// 1) 取消（空切片）→ cancelled=true
	stubOpenMultipleDialog(t, nil, nil)
	resCancel, err := ls.PickAndUploadAttachments()
	if err != nil || resCancel["cancelled"] != true {
		t.Fatalf("cancel expected cancelled=true, got %#v err=%v", resCancel, err)
	}

	// 2) 批量上传混合合法附件（.pdf/.txt）与非法/损坏文件（.svg/.exe/伪造.pdf/空文件）
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "report.pdf")
	txtPath := filepath.Join(dir, "readme.txt")
	svgPath := filepath.Join(dir, "vector.svg")
	exePath := filepath.Join(dir, "tool.exe")
	badPDF := filepath.Join(dir, "fake.pdf")
	emptyTxt := filepath.Join(dir, "empty.txt")
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(txtPath, []byte("hello attachment"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(svgPath, []byte("<svg></svg>"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exePath, []byte("MZ\x90\x00"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(badPDF, []byte("not a real pdf"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(emptyTxt, nil, 0600); err != nil {
		t.Fatal(err)
	}

	stubOpenMultipleDialog(t, []string{pdfPath, svgPath, exePath, badPDF, emptyTxt, txtPath}, nil)
	res, err := ls.PickAndUploadAttachments()
	if err != nil {
		t.Fatalf("PickAndUploadAttachments: %v", err)
	}
	if res["cancelled"] != false {
		t.Fatalf("expected cancelled=false, got %#v", res)
	}
	uploaded, ok := res["uploaded"].([]*UploadResult)
	if !ok || len(uploaded) != 2 {
		t.Fatalf("expected 2 uploaded attachments, got %#v", res["uploaded"])
	}
	failed, ok := res["failed"].([]map[string]any)
	if !ok || len(failed) != 4 {
		t.Fatalf("expected 4 failed items, got %#v", res["failed"])
	}
	if !uploaded[0].IsAttachment || uploaded[0].OriginalName != "report.pdf" || uploaded[0].MimeType != "application/pdf" {
		t.Fatalf("unexpected pdf result: %+v", uploaded[0])
	}
	if !uploaded[1].IsAttachment || uploaded[1].OriginalName != "readme.txt" || uploaded[1].Ext != ".txt" {
		t.Fatalf("unexpected txt result: %+v", uploaded[1])
	}
	// 确认两个附件均写入 sync_attachment_journal
	var jcnt int
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM sync_attachment_journal WHERE status = 'LOCAL'`).Scan(&jcnt); err != nil || jcnt != 2 {
		t.Fatalf("expected 2 LOCAL journal rows, got %d err=%v", jcnt, err)
	}
}

func TestAttachmentManagement_ListDeleteAndConflict(t *testing.T) {
	ls, _ := bootWithLogin(t)
	ls.ctx = context.Background()

	pdfBytes := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	up, err := ls.UploadAttachmentBytes("contract.pdf", pdfBytes)
	if err != nil {
		t.Fatalf("UploadAttachmentBytes: %v", err)
	}
	capsule := fmt.Sprintf(
		`<p><span data-type="attachment" data-attachment-src="%s" data-attachment-name="%s" data-attachment-size="%d" data-attachment-ext="%s" data-attachment-mime="%s">%s</span></p>`,
		up.URL, up.OriginalName, up.Size, up.Ext, up.MimeType, up.OriginalName,
	)
	noteA, err := ls.CreateNote("笔记A", capsule, "", nil)
	if err != nil {
		t.Fatalf("CreateNote A: %v", err)
	}
	noteB, err := ls.CreateNote("笔记B", capsule, "", nil)
	if err != nil {
		t.Fatalf("CreateNote B: %v", err)
	}

	// ListAttachments(nil) 与 ListAttachments(&noteA.ID)
	allRes, err := ls.ListAttachments(nil)
	if err != nil {
		t.Fatalf("ListAttachments(nil): %v", err)
	}
	allItems := allRes["attachments"].([]model.AttachmentItem)
	if len(allItems) != 1 || allItems[0].Filename != up.Filename || allItems[0].RefCount != 2 || !allItems[0].IsAttachment {
		t.Fatalf("unexpected ListAttachments(nil): %+v", allItems)
	}
	noteARes, err := ls.ListAttachments(&noteA.ID)
	if err != nil {
		t.Fatalf("ListAttachments(noteA): %v", err)
	}
	noteAItems := noteARes["attachments"].([]model.AttachmentItem)
	if len(noteAItems) != 1 || noteAItems[0].OriginalName != "contract.pdf" {
		t.Fatalf("unexpected ListAttachments(noteA): %+v", noteAItems)
	}

	// DeleteAttachment 排除 noteA 但仍被 noteB 引用，force=false → conflict=true, ref_count=1，不删文件
	delConflict, err := ls.DeleteAttachment(up.Filename, &noteA.ID, false)
	if err != nil {
		t.Fatalf("DeleteAttachment conflict should return structured map, got err: %v", err)
	}
	if delConflict["deleted"] != false || delConflict["conflict"] != true || delConflict["ref_count"] != 1 {
		t.Fatalf("unexpected conflict response: %#v", delConflict)
	}
	if _, statErr := os.Stat(filepath.Join(ls.uploader.Dir, up.Filename)); statErr != nil {
		t.Fatalf("file must remain on disk on conflict: %v", statErr)
	}
	_ = noteB

	// force=true → 删除文件、DB 记录与 journal
	delOK, err := ls.DeleteAttachment(up.Filename, &noteA.ID, true)
	if err != nil {
		t.Fatalf("DeleteAttachment force: %v", err)
	}
	if delOK["deleted"] != true {
		t.Fatalf("expected deleted=true, got %#v", delOK)
	}
	if _, statErr := os.Stat(filepath.Join(ls.uploader.Dir, up.Filename)); !os.IsNotExist(statErr) {
		t.Fatalf("file should be deleted after force delete, err=%v", statErr)
	}
	var jcnt int
	if err := database.DB.QueryRow(`SELECT COUNT(*) FROM sync_attachment_journal WHERE filename = ?`, up.Filename).Scan(&jcnt); err != nil || jcnt != 0 {
		t.Fatalf("journal row should be removed, got cnt=%d err=%v", jcnt, err)
	}

	// 再次删除不存在的文件 → ErrAttachmentNotFound
	if _, err := ls.DeleteAttachment(up.Filename, nil, false); !errors.Is(err, app.ErrAttachmentNotFound) {
		t.Fatalf("expected ErrAttachmentNotFound, got %v", err)
	}
}

func TestDynamicMaxAttachmentMB_Desktop(t *testing.T) {
	ls, _ := bootWithLogin(t)
	ls.ctx = context.Background()

	if err := model.SetConfig("max_attachment_mb", "1"); err != nil {
		t.Fatalf("set max_attachment_mb=1: %v", err)
	}
	t.Cleanup(func() { _ = model.SetConfig("max_attachment_mb", "30") })

	oversized := bytes.Repeat([]byte("x"), 1024*1024+64)
	if _, err := ls.UploadBytes("huge.txt", oversized); err == nil || !strings.Contains(err.Error(), "1MB") {
		t.Fatalf("UploadBytes should enforce dynamic 1MB limit, got err=%v", err)
	}
	if _, err := ls.UploadAttachmentBytes("huge.txt", oversized); err == nil || !strings.Contains(err.Error(), "1MB") {
		t.Fatalf("UploadAttachmentBytes should enforce dynamic 1MB limit, got err=%v", err)
	}

	dir := t.TempDir()
	bigTxt := filepath.Join(dir, "huge.txt")
	if err := os.WriteFile(bigTxt, oversized, 0600); err != nil {
		t.Fatal(err)
	}
	stubOpenMultipleDialog(t, []string{bigTxt}, nil)
	res, err := ls.PickAndUploadAttachments()
	if err != nil {
		t.Fatalf("PickAndUploadAttachments: %v", err)
	}
	failed := res["failed"].([]map[string]any)
	if len(failed) != 1 || !strings.Contains(failed[0]["error"].(string), "1MB") {
		t.Fatalf("expected 1MB failure in PickAndUploadAttachments, got %#v", failed)
	}
}

func TestDesktopUploadAssetMiddleware(t *testing.T) {
	ls, _ := bootWithLogin(t)
	ls.ctx = context.Background()

	pdfUp, err := ls.UploadAttachmentBytes("报告 2026.pdf", []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n"))
	if err != nil {
		t.Fatalf("upload pdf: %v", err)
	}
	mp4Bytes := []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 0, 1, 'i', 's', 'o', 'm', 'm', 'p', '4', '1'}
	mp4Up, err := ls.UploadAttachmentBytes("clip.mp4", mp4Bytes)
	if err != nil {
		t.Fatalf("upload mp4: %v", err)
	}

	mw := desktopUploadAssetMiddleware(ls.uploadDir)
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))

	// 1) 默认非图片附件强制 attachment 下载 + nosniff + application/octet-stream
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, pdfUp.URL, nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("default pdf status=%d", rec1.Code)
	}
	if ct := rec1.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("default pdf Content-Type=%q", ct)
	}
	if cd := rec1.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, "filename*=UTF-8''") {
		t.Fatalf("default pdf Content-Disposition=%q", cd)
	}
	if rec1.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff")
	}

	// 2) ?preview=1 PDF → CSP sandbox + application/pdf + inline
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, pdfUp.URL+"?preview=1", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("preview pdf status=%d", rec2.Code)
	}
	if csp := rec2.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") {
		t.Fatalf("preview pdf missing sandbox CSP: %q", csp)
	}
	if ct := rec2.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("preview pdf Content-Type=%q", ct)
	}
	if cd := rec2.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "inline;") {
		t.Fatalf("preview pdf Content-Disposition=%q", cd)
	}

	// 3) ?preview=1 MP4 + Range 请求 → HTTP 206 Partial Content + Accept-Ranges: bytes
	req3 := httptest.NewRequest(http.MethodGet, mp4Up.URL+"?preview=1", nil)
	req3.Header.Set("Range", "bytes=4-7")
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusPartialContent {
		t.Fatalf("range mp4 expected 206, got %d", rec3.Code)
	}
	if rec3.Header().Get("Accept-Ranges") != "bytes" || rec3.Header().Get("Content-Type") != "video/mp4" {
		t.Fatalf("unexpected media headers: %v", rec3.Header())
	}
	if rec3.Body.String() != "ftyp" {
		t.Fatalf("unexpected range body: %q", rec3.Body.String())
	}

	// 4) 路径穿越拒绝 404
	rec4 := httptest.NewRecorder()
	handler.ServeHTTP(rec4, httptest.NewRequest(http.MethodGet, "/uploads/../secret.txt", nil))
	if rec4.Code != http.StatusNotFound {
		t.Fatalf("path traversal should be 404, got %d", rec4.Code)
	}
}
