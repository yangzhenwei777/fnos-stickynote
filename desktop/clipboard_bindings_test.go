package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"stickynote/model"
)

func TestReadClipboardText_NotReady(t *testing.T) {
	svc := &LocalService{}
	_, err := svc.ReadClipboardText()
	if err == nil {
		t.Fatal("expected error when ctx is nil")
	}
}

func TestReadClipboardText_SuccessAndError(t *testing.T) {
	orig := clipboardGetText
	t.Cleanup(func() { clipboardGetText = orig })

	svc := &LocalService{ctx: context.Background()}

	clipboardGetText = func(_ context.Context) (string, error) {
		return "hello clipboard", nil
	}
	got, err := svc.ReadClipboardText()
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if got != "hello clipboard" {
		t.Fatalf("want 'hello clipboard', got %q", got)
	}

	clipboardGetText = func(_ context.Context) (string, error) {
		return "", errors.New("clip unavailable")
	}
	if _, err := svc.ReadClipboardText(); err == nil {
		t.Fatal("expected error from clipboard provider")
	}
}

func makeDesktopAnimGIF(t *testing.T) []byte {
	t.Helper()
	pal := color.Palette{color.Black, color.White}
	f1 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	f2 := image.NewPaletted(image.Rect(0, 0, 4, 4), pal)
	f2.SetColorIndex(0, 0, 1)
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{f1, f2}, Delay: []int{8, 8}}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReadClipboardPayload_FilesAndFallback(t *testing.T) {
	ls, _ := bootWithLogin(t)
	ls.ctx = context.Background()

	origText := clipboardGetText
	origNative := clipboardGetNative
	t.Cleanup(func() {
		clipboardGetText = origText
		clipboardGetNative = origNative
	})

	dir := t.TempDir()
	gifBytes := makeDesktopAnimGIF(t)
	gifPath := filepath.Join(dir, "anim.gif")
	txtPath := filepath.Join(dir, "notes.txt")
	pdfPath := filepath.Join(dir, "spec.pdf")
	svgPath := filepath.Join(dir, "evil.svg")
	exePath := filepath.Join(dir, "run.exe")
	if err := os.WriteFile(gifPath, gifBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(txtPath, []byte("plain attachment text"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(svgPath, []byte("<svg><script>alert(1)</script></svg>"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exePath, []byte("MZ\x90\x00"), 0600); err != nil {
		t.Fatal(err)
	}

	// 1. CF_HDROP 混合合法 GIF + 合法 .txt 附件 + 禁用的 .svg/.exe：返回 kind=mixed，.svg/.exe 被拒绝跳过
	clipboardGetNative = func(_ int64) (*nativeClipboardData, error) {
		return &nativeClipboardData{FilePaths: []string{gifPath, txtPath, svgPath, exePath}}, nil
	}
	res, err := ls.ReadClipboardPayload()
	if err != nil {
		t.Fatalf("ReadClipboardPayload mixed files: %v", err)
	}
	if res.Kind != "mixed" || len(res.URLs) != 1 || !strings.HasSuffix(res.URLs[0], ".gif") || len(res.Attachments) != 1 || res.SkippedFiles != 2 {
		t.Fatalf("unexpected mixed payload: %+v", res)
	}
	if !res.Attachments[0].IsAttachment || res.Attachments[0].OriginalName != "notes.txt" || res.Attachments[0].Ext != ".txt" {
		t.Fatalf("unexpected attachment metadata: %+v", res.Attachments[0])
	}
	// 验证落盘字节与原动图完全一致
	stored, err := os.ReadFile(filepath.Join(ls.uploader.Dir, filepath.Base(res.URLs[0])))
	if err != nil || !bytes.Equal(stored, gifBytes) {
		t.Fatalf("stored gif mismatch: err=%v len=%d", err, len(stored))
	}

	// 2. CF_HDROP 仅图片（保持向后兼容 kind="images"）
	clipboardGetNative = func(_ int64) (*nativeClipboardData, error) {
		return &nativeClipboardData{FilePaths: []string{gifPath}}, nil
	}
	resImgOnly, err := ls.ReadClipboardPayload()
	if err != nil || resImgOnly.Kind != "images" || len(resImgOnly.URLs) != 1 || len(resImgOnly.Attachments) != 0 {
		t.Fatalf("unexpected image-only payload: %+v err=%v", resImgOnly, err)
	}

	// 3. CF_HDROP 仅通用附件（kind="attachments"）
	clipboardGetNative = func(_ int64) (*nativeClipboardData, error) {
		return &nativeClipboardData{FilePaths: []string{pdfPath, svgPath}}, nil
	}
	resAttOnly, err := ls.ReadClipboardPayload()
	if err != nil || resAttOnly.Kind != "attachments" || len(resAttOnly.Attachments) != 1 || resAttOnly.SkippedFiles != 1 {
		t.Fatalf("unexpected attachment-only payload: %+v err=%v", resAttOnly, err)
	}
	if resAttOnly.Attachments[0].MimeType != "application/pdf" || resAttOnly.Attachments[0].OriginalName != "spec.pdf" {
		t.Fatalf("unexpected pdf attachment result: %+v", resAttOnly.Attachments[0])
	}

	// 4. 动态 max_attachment_mb=1 生效：超限 .txt 被跳过
	if err := model.SetConfig("max_attachment_mb", "1"); err != nil {
		t.Fatalf("set max_attachment_mb=1: %v", err)
	}
	t.Cleanup(func() { _ = model.SetConfig("max_attachment_mb", "30") })
	bigTxt := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(bigTxt, bytes.Repeat([]byte("a"), 1024*1024+16), 0600); err != nil {
		t.Fatal(err)
	}
	clipboardGetNative = func(_ int64) (*nativeClipboardData, error) {
		return &nativeClipboardData{FilePaths: []string{bigTxt}}, nil
	}
	resBig, err := ls.ReadClipboardPayload()
	if err != nil || resBig.Kind != "empty" || resBig.SkippedFiles != 1 {
		t.Fatalf("oversized clipboard file should be skipped, got %+v err=%v", resBig, err)
	}

	// 5. 原生字节流 GIF
	clipboardGetNative = func(_ int64) (*nativeClipboardData, error) {
		return &nativeClipboardData{ImageName: "clipboard.gif", ImageData: gifBytes}, nil
	}
	res2, err := ls.ReadClipboardPayload()
	if err != nil || res2.Kind != "images" || len(res2.URLs) != 1 {
		t.Fatalf("unexpected raw image payload: %+v err=%v", res2, err)
	}

	// 6. 回退到纯文本
	clipboardGetNative = func(_ int64) (*nativeClipboardData, error) { return nil, nil }
	clipboardGetText = func(_ context.Context) (string, error) { return "剪贴板文字", nil }
	res3, err := ls.ReadClipboardPayload()
	if err != nil || res3.Kind != "text" || res3.Text != "剪贴板文字" {
		t.Fatalf("unexpected text fallback payload: %+v err=%v", res3, err)
	}
}
