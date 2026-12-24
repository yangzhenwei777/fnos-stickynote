package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"stickynote/database"
	"stickynote/model"
)

func TestValidateAttachmentBytes_AllAllowedFormats(t *testing.T) {
	ole2 := []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1, 0x00, 0x00}
	zipHdr := []byte{'P', 'K', 0x03, 0x04, 0x14, 0x00, 0x00, 0x00}
	mp4Hdr := []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}
	movHdr := []byte{0x00, 0x00, 0x00, 0x14, 'f', 't', 'y', 'p', 'q', 't', ' ', ' '}
	wavHdr := []byte{'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00, 'W', 'A', 'V', 'E'}
	mp3ID3 := []byte{'I', 'D', '3', 0x03, 0x00, 0x00, 0x00}
	mp3Frame := []byte{0xFF, 0xFB, 0x90, 0x64, 0x00}
	webmHdr := []byte{0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42}
	sevenZ := []byte{0x37, 0x7A, 0xBC, 0xAF, 0x27, 0x1C, 0x00, 0x04}
	rarHdr := []byte{'R', 'a', 'r', '!', 0x1A, 0x07, 0x01, 0x00}

	cases := []struct {
		ext      string
		data     []byte
		wantMIME string
	}{
		{".pdf", []byte("%PDF-1.7\n1 0 obj\nendobj\n"), "application/pdf"},
		{".doc", ole2, "application/msword"},
		{".xls", ole2, "application/vnd.ms-excel"},
		{".ppt", ole2, "application/vnd.ms-powerpoint"},
		{".docx", zipHdr, "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{".xlsx", zipHdr, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
		{".pptx", zipHdr, "application/vnd.openxmlformats-officedocument.presentationml.presentation"},
		{".txt", []byte("hello world\n中文测试\n"), "text/plain; charset=utf-8"},
		{".md", []byte("# 标题\n\n正文"), "text/markdown; charset=utf-8"},
		{".csv", []byte("a,b,c\n1,2,3\n"), "text/csv; charset=utf-8"},
		{".json", []byte(`{"ok":true}`), "application/json; charset=utf-8"},
		{".xml", []byte(`<root><item>1</item></root>`), "application/xml; charset=utf-8"},
		{".yaml", []byte("key: value\n"), "application/yaml; charset=utf-8"},
		{".yml", []byte("key: value\n"), "application/yaml; charset=utf-8"},
		{".log", []byte("2026-01-01 INFO started\n"), "text/plain; charset=utf-8"},
		{".zip", zipHdr, "application/zip"},
		{".7z", sevenZ, "application/x-7z-compressed"},
		{".rar", rarHdr, "application/vnd.rar"},
		{".mp3", mp3ID3, "audio/mpeg"},
		{".mp3", mp3Frame, "audio/mpeg"},
		{".wav", wavHdr, "audio/wav"},
		{".m4a", mp4Hdr, "audio/mp4"},
		{".mp4", mp4Hdr, "video/mp4"},
		{".mov", movHdr, "video/quicktime"},
		{".webm", webmHdr, "video/webm"},
	}

	for _, tc := range cases {
		got, err := ValidateAttachmentBytes(tc.ext, tc.data)
		if err != nil {
			t.Errorf("ext=%s 应通过校验, got err=%v", tc.ext, err)
			continue
		}
		if got != tc.wantMIME {
			t.Errorf("ext=%s MIME=%q want %q", tc.ext, got, tc.wantMIME)
		}
	}
}

func TestValidateUploadBytes_RejectsDangerousAndSpoofed(t *testing.T) {
	disallowed := []string{
		".svg", ".html", ".htm", ".js", ".mjs", ".css",
		".exe", ".bat", ".cmd", ".sh", ".msi", ".apk",
		".docm", ".xlsm", ".pptm", ".php",
	}
	for _, ext := range disallowed {
		if IsAllowedUploadExt(ext) {
			t.Errorf("危险扩展名 %q 绝不能在白名单中", ext)
		}
		if _, _, err := ValidateUploadBytes(ext, []byte("harmless content")); !errors.Is(err, ErrFileTypeRejected) {
			t.Errorf("危险扩展名 %q 应返回 ErrFileTypeRejected, got %v", ext, err)
		}
	}

	// 二进制伪装与空文件
	spoofCases := []struct {
		name string
		ext  string
		data []byte
	}{
		{"empty txt", ".txt", nil},
		{"html as pdf", ".pdf", []byte("<html><script>alert(1)</script></html>")},
		{"text as zip", ".zip", []byte("not a zip archive")},
		{"text as docx", ".docx", []byte("not an ooxml document")},
		{"text as doc", ".doc", []byte("not ole2")},
		{"text as 7z", ".7z", []byte("not 7z")},
		{"text as rar", ".rar", []byte("not rar")},
		{"text as mp4", ".mp4", []byte("not mp4 video")},
		{"text as wav", ".wav", []byte("RIFFxxxxAVI ")},
		{"text as mp3", ".mp3", []byte("not mp3 audio")},
		{"text as webm", ".webm", []byte("not webm")},
		{"nul bytes as txt", ".txt", []byte("hello\x00world")},
		{"elf as md", ".md", []byte{0x7F, 'E', 'L', 'F', 0x02, 0x01}},
		{"pe as log", ".log", []byte{'M', 'Z', 0x90, 0x00, 0x03, 0x00}},
		{"pdf as txt", ".txt", []byte("%PDF-1.4\nbody")},
		{"zip as json", ".json", []byte{'P', 'K', 0x03, 0x04, 'a', 'b'}},
	}
	for _, tc := range spoofCases {
		if _, err := ValidateAttachmentBytes(tc.ext, tc.data); !errors.Is(err, ErrFileTypeRejected) {
			t.Errorf("%s (%s) 应返回 ErrFileTypeRejected, got %v", tc.name, tc.ext, err)
		}
	}
}

func TestUploadService_AttachmentLifecycle(t *testing.T) {
	setupDB(t)
	dir := t.TempDir()
	up := NewUploadService(dir)

	pdfData := []byte("%PDF-1.5\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	res, err := up.SaveAttachmentBytes(1, `C:\docs\年度报告.pdf`, pdfData)
	if err != nil {
		t.Fatalf("SaveAttachmentBytes failed: %v", err)
	}
	if !res.IsAttachment || res.Ext != ".pdf" || res.MimeType != "application/pdf" || res.OriginalName != "年度报告.pdf" {
		t.Fatalf("UploadResult 不符: %+v", res)
	}

	// ReadStored 返回规范 MIME
	gotBytes, gotMIME, err := up.ReadStored(res.Filename)
	if err != nil || string(gotBytes) != string(pdfData) || gotMIME != "application/pdf" {
		t.Fatalf("ReadStored 不符: mime=%q err=%v", gotMIME, err)
	}

	// 关联到笔记并验证 ListAttachments 与 DeleteAttachment 引用保护
	svc := NewNoteService(100)
	note, err := svc.CreateNote(1, "含附件", `<p><span data-type="attachment" data-attachment-src="`+res.URL+`" data-attachment-name="年度报告.pdf" data-attachment-size="31" data-attachment-ext=".pdf" data-attachment-mime="application/pdf">年度报告.pdf</span></p>`, "", nil)
	if err != nil {
		t.Fatal(err)
	}

	items, err := up.ListAttachments(1, &note.ID)
	if err != nil || len(items) != 1 || items[0].RefCount != 1 || !items[0].IsAttachment {
		t.Fatalf("ListAttachments(noteID) 不符: %+v err=%v", items, err)
	}

	// 未传 excludeNoteID 且 force=false → ErrAttachmentReferenced
	refCnt, err := up.DeleteAttachment(1, res.Filename, nil, false)
	if !errors.Is(err, ErrAttachmentReferenced) || refCnt != 1 {
		t.Fatalf("被引用删除应报 ErrAttachmentReferenced (ref=1), got ref=%d err=%v", refCnt, err)
	}

	// 非本人删除 → ErrAttachmentNotFound
	if _, err := up.DeleteAttachment(2, res.Filename, nil, true); !errors.Is(err, ErrAttachmentNotFound) {
		t.Fatalf("非本人删除应报 ErrAttachmentNotFound, got %v", err)
	}

	// 传入 excludeNoteID → 允许删除并物理移除文件与 DB 行
	if _, err := up.DeleteAttachment(1, res.Filename, &note.ID, false); err != nil {
		t.Fatalf("排除当前笔记后删除应成功: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, res.Filename)); !os.IsNotExist(err) {
		t.Fatalf("删除后物理文件应不存在, err=%v", err)
	}
	if _, err := model.GetUploadRecord(res.Filename); err == nil {
		t.Fatal("删除后 uploads 记录应已移除")
	}
	_ = database.DB
}
