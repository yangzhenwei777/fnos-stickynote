package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
	"stickynote/database"
	"stickynote/model"
)

func TestShareMediaAndUserShareManagement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cleanup := setupNoteDB(t)
	defer cleanup()

	upDir := t.TempDir()
	prevDir := uploadDir
	SetUploadDir(upDir)
	defer SetUploadDir(prevDir)

	user, err := model.RegisterUser("sharemgr", "Passw0rd!2026", "q", "a")
	if err != nil {
		t.Fatal(err)
	}
	uid := user.ID

	// 准备 5 类文件：图片、平铺视频、胶囊视频、PDF 附件、未引用文件
	imgName := "img1.png"
	blockVid := "vid-block.mp4"
	inlineVid := "vid-inline.mp4"
	pdfName := "doc1.pdf"
	otherName := "other.png"
	_ = os.WriteFile(filepath.Join(upDir, imgName), []byte("\x89PNG\r\n\x1a\nfake"), 0600)
	_ = os.WriteFile(filepath.Join(upDir, blockVid), []byte("0000ftypmp42video-block-data"), 0600)
	_ = os.WriteFile(filepath.Join(upDir, inlineVid), []byte("0000ftypmp42video-inline-data"), 0600)
	_ = os.WriteFile(filepath.Join(upDir, pdfName), []byte("%PDF-1.4 fake pdf"), 0600)
	_ = os.WriteFile(filepath.Join(upDir, otherName), []byte("\x89PNG\r\n\x1a\nother"), 0600)

	_ = model.RecordUpload(imgName, uid, 12)
	_ = model.RecordUpload(blockVid, uid, 28)
	_ = model.RecordUpload(inlineVid, uid, 29)
	_ = model.RecordUpload(pdfName, uid, 17)
	_ = model.RecordUpload(otherName, uid, 13)

	html := `<p><img src="/uploads/` + imgName + `"></p>` +
		`<p><span data-type="attachment" data-attachment-src="/uploads/` + blockVid + `" data-attachment-name="demo.mp4" data-attachment-ext=".mp4" data-attachment-display="block">demo.mp4</span></p>` +
		`<p><span data-type="attachment" data-attachment-src="/uploads/` + inlineVid + `" data-attachment-name="clip.mp4" data-attachment-ext=".mp4" data-attachment-display="inline">clip.mp4</span></p>` +
		`<p><span data-type="attachment" data-attachment-src="/uploads/` + pdfName + `" data-attachment-name="spec.pdf" data-attachment-ext=".pdf">spec.pdf</span></p>`

	note, err := model.CreateNote(uid, "多媒体分享", html, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	share, token, err := model.CreateNoteShare(uid, note.ID, 7, false)
	if err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.GET("/api/share/:token/files/:name", ServeSharedUpload)
	auth := r.Group("/api", func(c *gin.Context) {
		c.Set("userID", uid)
		c.Next()
	})
	auth.GET("/shares", ListUserShares)
	auth.PATCH("/shares/:share_id", UpdateUserShare)
	auth.DELETE("/shares/:share_id", RevokeUserShare)
	auth.POST("/notes/by-sync/:sync_id/share", CreateNoteShareBySyncID)
	auth.GET("/notes/by-sync/:sync_id/shares", ListNoteSharesBySyncID)
	auth.DELETE("/notes/by-sync/:sync_id/shares/:share_id", RevokeNoteShareBySyncID)

	// 1. 图片始终允许
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/share/"+token+"/files/"+imgName, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("shared image expected 200, got %d", w.Code)
	}

	// 2. 未引用文件严禁越权访问
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/share/"+token+"/files/"+otherName, nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("unreferenced file expected 404, got %d", w.Code)
	}

	// 3. 平铺视频始终允许播放与下载（即使 allow_attachment_download=false）
	w = httptest.NewRecorder()
	reqRange := httptest.NewRequest(http.MethodGet, "/api/share/"+token+"/files/"+blockVid+"?preview=1", nil)
	reqRange.Header.Set("Range", "bytes=0-7")
	r.ServeHTTP(w, reqRange)
	if w.Code != http.StatusPartialContent {
		t.Fatalf("block video range expected 206, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/share/"+token+"/files/"+blockVid+"?download=1", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("block video download expected 200, got %d", w.Code)
	}

	// 4. 默认未勾选允许下载：胶囊视频与 PDF 均被拒绝（403）
	for _, fn := range []string{inlineVid, pdfName} {
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/share/"+token+"/files/"+fn+"?download=1", nil))
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s expected 403 when disabled, got %d", fn, w.Code)
		}
	}

	// 5. 个人中心【我的分享】列出 + 实时开启允许下载
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/shares", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("list user shares status=%d", w.Code)
	}
	var listResp struct {
		Shares []model.NoteShare `json:"shares"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil || len(listResp.Shares) != 1 || listResp.Shares[0].Token != token {
		t.Fatalf("unexpected list resp: %s", w.Body.String())
	}

	w = httptest.NewRecorder()
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/shares/"+strconv.FormatInt(share.ID, 10), bytes.NewBufferString(`{"allow_attachment_download":true}`))
	patchReq.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, patchReq)
	if w.Code != http.StatusOK {
		t.Fatalf("patch share status=%d body=%s", w.Code, w.Body.String())
	}

	// 6. 开启后立即生效：胶囊视频与 PDF 均可直接下载（200）
	for _, fn := range []string{inlineVid, pdfName} {
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/share/"+token+"/files/"+fn+"?download=1", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s expected 200 after enable, got %d", fn, w.Code)
		}
	}

	// 7. 取消分享后立即失效
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/shares/"+strconv.FormatInt(share.ID, 10), nil))
	if w.Code != http.StatusOK {
		t.Fatalf("revoke share status=%d", w.Code)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/share/"+token+"/files/"+imgName, nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("revoked share image expected 404, got %d", w.Code)
	}

	// 8. 桌面端 by-sync 接口闭环
	var syncID string
	_ = database.DB.QueryRow("SELECT COALESCE(sync_id, '') FROM notes WHERE id = ?", note.ID).Scan(&syncID)
	if syncID == "" {
		syncID = "test-sync-id-share"
		_, _ = database.DB.Exec("UPDATE notes SET sync_id = ? WHERE id = ?", syncID, note.ID)
	}
	if syncID != "" {
		w = httptest.NewRecorder()
		reqCreate := httptest.NewRequest(http.MethodPost, "/api/notes/by-sync/"+syncID+"/share", bytes.NewBufferString(`{"expires_in_days":7,"allow_attachment_download":true}`))
		reqCreate.Header.Set("Content-Type", "application/json")
		r.ServeHTTP(w, reqCreate)
		if w.Code != http.StatusCreated {
			t.Fatalf("by-sync create share status=%d body=%s", w.Code, w.Body.String())
		}
		var created struct {
			ID int64 `json:"id"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &created)
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/notes/by-sync/"+syncID+"/shares", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("by-sync list shares status=%d", w.Code)
		}
		w = httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/notes/by-sync/"+syncID+"/shares/"+strconv.FormatInt(created.ID, 10), nil))
		if w.Code != http.StatusOK {
			t.Fatalf("by-sync revoke share status=%d", w.Code)
		}
	}
}
