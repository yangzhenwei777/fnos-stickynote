package router

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"stickynote/database"
	"stickynote/handler"
	"stickynote/model"
)

// TestSetupShareMediaThroughAppBaseHandler 经由完整 router.Setup()（含 appBaseHandler 前置路径还原）
// 验证根路径与 /app/stickynote 子路径下分享图片、平铺视频（206/200）与受控附件（403）绝不误撞 /uploads 401。
func TestSetupShareMediaThroughAppBaseHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "router_share.db")
	if err := database.Init(dbPath, "1.0.0"); err != nil {
		t.Fatalf("db init: %v", err)
	}
	defer database.Close()

	upDir := filepath.Join(tmp, "uploads")
	if err := os.MkdirAll(upDir, 0700); err != nil {
		t.Fatal(err)
	}
	handler.SetUploadDir(upDir)

	user, err := model.RegisterUser("rshare", "Passw0rd!2026", "q", "a")
	if err != nil {
		t.Fatal(err)
	}
	imgName := "rimg.png"
	vidName := "rvid.mp4"
	pdfName := "rdoc.pdf"
	_ = os.WriteFile(filepath.Join(upDir, imgName), []byte("\x89PNG\r\n\x1a\nfake"), 0600)
	_ = os.WriteFile(filepath.Join(upDir, vidName), []byte("0000ftypmp42router-video-bytes"), 0600)
	_ = os.WriteFile(filepath.Join(upDir, pdfName), []byte("%PDF-1.4 router pdf"), 0600)
	_ = model.RecordUpload(imgName, user.ID, 12)
	_ = model.RecordUpload(vidName, user.ID, 30)
	_ = model.RecordUpload(pdfName, user.ID, 19)

	html := `<p><img src="/uploads/` + imgName + `"></p>` +
		`<p><span data-type="attachment" data-attachment-src="/uploads/` + vidName + `" data-attachment-name="v.mp4" data-attachment-ext=".mp4" data-attachment-display="block">v.mp4</span></p>` +
		`<p><span data-type="attachment" data-attachment-src="/uploads/` + pdfName + `" data-attachment-name="d.pdf" data-attachment-ext=".pdf">d.pdf</span></p>`
	note, err := model.CreateNote(user.ID, "完整路由分享测试", html, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	_, token, err := model.CreateNoteShare(user.ID, note.ID, 7, false)
	if err != nil {
		t.Fatal(err)
	}

	h := Setup(upDir, "")

	for _, prefix := range []string{"", "/app/stickynote"} {
		// 1. 匿名图片 -> 200
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, prefix+"/api/share/"+token+"/files/"+imgName, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("prefix=%q image expected 200, got %d body=%s", prefix, w.Code, w.Body.String())
		}

		// 2. 匿名平铺视频 Range -> 206；下载 -> 200（即使 allow_attachment_download=false）
		w = httptest.NewRecorder()
		reqRange := httptest.NewRequest(http.MethodGet, prefix+"/api/share/"+token+"/files/"+vidName+"?preview=1", nil)
		reqRange.Header.Set("Range", "bytes=0-7")
		h.ServeHTTP(w, reqRange)
		if w.Code != http.StatusPartialContent {
			t.Fatalf("prefix=%q block video range expected 206, got %d", prefix, w.Code)
		}
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, prefix+"/api/share/"+token+"/files/"+vidName+"?download=1", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("prefix=%q block video download expected 200, got %d", prefix, w.Code)
		}

		// 3. 匿名普通附件未开启下载 -> 403 且文案为「此文档禁止下载附件。」
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, prefix+"/api/share/"+token+"/files/"+pdfName+"?download=1&check=1", nil))
		if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "此文档禁止下载附件。") {
			t.Fatalf("prefix=%q pdf expected 403 with exact message, got %d body=%s", prefix, w.Code, w.Body.String())
		}
	}
}
