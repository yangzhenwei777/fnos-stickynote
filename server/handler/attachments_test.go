package handler

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"stickynote/model"
)

func doMultipartUpload(t *testing.T, userID int64, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/upload", &buf)
	c.Request.Header.Set("Content-Type", mw.FormDataContentType())
	if userID > 0 {
		c.Set("userID", userID)
	}
	Upload(c)
	return w
}

func TestUploadAndServeAttachmentsSecurityContract(t *testing.T) {
	cleanup := setupNoteDB(t)
	defer cleanup()

	u1, err := model.RegisterUser("att_u1", "Passw0rd!2026", "q", "a")
	if err != nil {
		t.Fatal(err)
	}
	u2, err := model.RegisterUser("att_u2", "Passw0rd!2026", "q", "a")
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	oldDir := uploadDir
	SetUploadDir(dir)
	defer func() { uploadDir = oldDir }()

	// 1. 上传合法 PDF 附件 → 返回完整元数据 + 向后兼容 url
	pdfData := []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	w := doMultipartUpload(t, u1.ID, "测试报告.pdf", pdfData)
	if w.Code != http.StatusOK {
		t.Fatalf("PDF upload want 200, got %d body=%s", w.Code, w.Body.String())
	}
	var upResp struct {
		URL          string `json:"url"`
		Filename     string `json:"filename"`
		OriginalName string `json:"original_name"`
		Size         int64  `json:"size"`
		MimeType     string `json:"mime_type"`
		Ext          string `json:"ext"`
		IsAttachment bool   `json:"is_attachment"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &upResp); err != nil {
		t.Fatal(err)
	}
	if !upResp.IsAttachment || upResp.Ext != ".pdf" || upResp.MimeType != "application/pdf" || upResp.OriginalName != "测试报告.pdf" || upResp.URL != "/uploads/"+upResp.Filename {
		t.Fatalf("PDF 响应字段不符: %+v", upResp)
	}

	// 2. 拒绝危险格式 .svg / .html / .exe / .docm 与伪造 PDF
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"evil.svg", []byte(`<svg onload="alert(1)"></svg>`)},
		{"evil.html", []byte(`<script>alert(1)</script>`)},
		{"evil.exe", []byte{'M', 'Z', 0x90, 0x00}},
		{"macro.docm", []byte{'P', 'K', 0x03, 0x04}},
		{"fake.pdf", []byte("not a real pdf")},
	} {
		rw := doMultipartUpload(t, u1.ID, tc.name, tc.data)
		if rw.Code != http.StatusBadRequest {
			t.Fatalf("%s 应 400 拒绝, got %d body=%s", tc.name, rw.Code, rw.Body.String())
		}
	}

	// 3. 动态 max_attachment_mb 拦截超限文件
	if err := model.SetConfig("max_attachment_mb", "1"); err != nil {
		t.Fatal(err)
	}
	bigTxt := bytes.Repeat([]byte("a"), 2*1024*1024)
	bw := doMultipartUpload(t, u1.ID, "big.txt", bigTxt)
	if bw.Code != http.StatusBadRequest || !strings.Contains(bw.Body.String(), "1MB") {
		t.Fatalf("2MB 文件超过 1MB 动态上限应 400, got %d body=%s", bw.Code, bw.Body.String())
	}

	// 4. GET /uploads/:name 默认与 ?download=1 → 强制下载头
	for _, query := range []string{"", "?download=1"} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/uploads/"+upResp.Filename+query, nil)
		c.Params = gin.Params{{Key: "name", Value: upResp.Filename}}
		c.Set("userID", u1.ID)
		c.Set("role", "user")
		ServeUpload(c)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s want 200, got %d", query, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
			t.Fatalf("GET %s Content-Type=%q want application/octet-stream", query, ct)
		}
		if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, "filename*=UTF-8''") {
			t.Fatalf("GET %s Content-Disposition=%q 不符 RFC5987 attachment", query, cd)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("GET %s 缺少 nosniff", query)
		}
		if rec.Header().Get("Cache-Control") != "private, max-age=3600" {
			t.Fatalf("GET %s Cache-Control=%q want private, max-age=3600", query, rec.Header().Get("Cache-Control"))
		}
	}

	// 5. GET /uploads/:name?preview=1（PDF）→ CSP sandbox + inline + canonical MIME
	recPrev := httptest.NewRecorder()
	cPrev, _ := gin.CreateTestContext(recPrev)
	cPrev.Request = httptest.NewRequest(http.MethodGet, "/uploads/"+upResp.Filename+"?preview=1", nil)
	cPrev.Params = gin.Params{{Key: "name", Value: upResp.Filename}}
	cPrev.Set("userID", u1.ID)
	cPrev.Set("role", "user")
	ServeUpload(cPrev)
	if recPrev.Code != http.StatusOK {
		t.Fatalf("PDF preview want 200, got %d", recPrev.Code)
	}
	if csp := recPrev.Header().Get("Content-Security-Policy"); csp != attachmentPreviewSandboxCSP {
		t.Fatalf("PDF preview CSP=%q want %q", csp, attachmentPreviewSandboxCSP)
	}
	if ct := recPrev.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("PDF preview Content-Type=%q want application/pdf", ct)
	}
	if cd := recPrev.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "inline;") {
		t.Fatalf("PDF preview Content-Disposition=%q want inline", cd)
	}

	// 6. 非本人不可访问（哪怕带 ?preview=1）
	recOther := httptest.NewRecorder()
	cOther, _ := gin.CreateTestContext(recOther)
	cOther.Request = httptest.NewRequest(http.MethodGet, "/uploads/"+upResp.Filename+"?preview=1", nil)
	cOther.Params = gin.Params{{Key: "name", Value: upResp.Filename}}
	cOther.Set("userID", u2.ID)
	cOther.Set("role", "user")
	ServeUpload(cOther)
	if recOther.Code != http.StatusNotFound {
		t.Fatalf("非本人 preview 应 404, got %d", recOther.Code)
	}

	// 7. 音视频 ?preview=1 + Range: bytes=0-7 → HTTP 206 + Accept-Ranges + 无 gzip 破坏
	mp4Bytes := append([]byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}, bytes.Repeat([]byte("V"), 64)...)
	mw := doMultipartUpload(t, u1.ID, "clip.mp4", mp4Bytes)
	if mw.Code != http.StatusOK {
		t.Fatalf("MP4 upload want 200, got %d body=%s", mw.Code, mw.Body.String())
	}
	var mp4Resp struct {
		Filename string `json:"filename"`
	}
	_ = json.Unmarshal(mw.Body.Bytes(), &mp4Resp)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(gzip.Gzip(gzip.DefaultCompression, gzip.WithExcludedExtensions([]string{".mp4"})))
	r.GET("/uploads/:name", func(c *gin.Context) {
		c.Set("userID", u1.ID)
		c.Set("role", "user")
		ServeUpload(c)
	})
	rangeReq := httptest.NewRequest(http.MethodGet, "/uploads/"+mp4Resp.Filename+"?preview=1", nil)
	rangeReq.Header.Set("Range", "bytes=0-7")
	rangeReq.Header.Set("Accept-Encoding", "gzip")
	rangeRec := httptest.NewRecorder()
	r.ServeHTTP(rangeRec, rangeReq)
	if rangeRec.Code != http.StatusPartialContent {
		t.Fatalf("MP4 Range 请求应 206, got %d", rangeRec.Code)
	}
	if rangeRec.Header().Get("Accept-Ranges") != "bytes" || rangeRec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("MP4 Range 响应头异常: Accept-Ranges=%q Content-Encoding=%q", rangeRec.Header().Get("Accept-Ranges"), rangeRec.Header().Get("Content-Encoding"))
	}
	if rangeRec.Body.Len() != 8 {
		t.Fatalf("MP4 Range bytes=0-7 应返回 8 字节, got %d", rangeRec.Body.Len())
	}
}

func TestListAndDeleteAttachmentsEndpoints(t *testing.T) {
	cleanup := setupNoteDB(t)
	defer cleanup()

	u1, _ := model.RegisterUser("list_u1", "Passw0rd!2026", "q", "a")
	u2, _ := model.RegisterUser("list_u2", "Passw0rd!2026", "q", "a")

	dir := t.TempDir()
	oldDir := uploadDir
	SetUploadDir(dir)
	defer func() { uploadDir = oldDir }()

	pdfBytes := []byte("%PDF-1.4\n%%EOF\n")
	uw := doMultipartUpload(t, u1.ID, "spec.pdf", pdfBytes)
	if uw.Code != http.StatusOK {
		t.Fatalf("upload failed: %d %s", uw.Code, uw.Body.String())
	}
	var up struct {
		Filename string `json:"filename"`
		URL      string `json:"url"`
	}
	_ = json.Unmarshal(uw.Body.Bytes(), &up)

	n1, err := model.CreateNote(u1.ID, "笔记1", `<p><span data-type="attachment" data-attachment-src="`+up.URL+`" data-attachment-name="spec.pdf" data-attachment-size="15" data-attachment-ext=".pdf" data-attachment-mime="application/pdf">spec.pdf</span></p>`, "", 0)
	if err != nil {
		t.Fatal(err)
	}
	n2, err := model.CreateNote(u1.ID, "笔记2", `<p><span data-type="attachment" data-attachment-src="`+up.URL+`" data-attachment-name="spec.pdf" data-attachment-size="15" data-attachment-ext=".pdf" data-attachment-mime="application/pdf">spec.pdf</span></p>`, "", 0)
	if err != nil {
		t.Fatal(err)
	}

	// GET /api/attachments?note_id=n1.ID → 返回 1 条，ref_count=2
	cList, wList := newNoteContext(http.MethodGet, "/api/attachments?note_id="+strconv.FormatInt(n1.ID, 10), "")
	cList.Set("userID", u1.ID)
	ListAttachments(cList)
	if wList.Code != http.StatusOK {
		t.Fatalf("ListAttachments want 200, got %d body=%s", wList.Code, wList.Body.String())
	}
	var listResp struct {
		Attachments []model.AttachmentItem `json:"attachments"`
	}
	if err := json.Unmarshal(wList.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Attachments) != 1 || listResp.Attachments[0].RefCount != 2 || listResp.Attachments[0].OriginalName != "spec.pdf" {
		t.Fatalf("ListAttachments 结果不符: %+v", listResp.Attachments)
	}

	// 非本人查询他人 note_id → 404
	cOther, wOther := newNoteContext(http.MethodGet, "/api/attachments?note_id="+strconv.FormatInt(n1.ID, 10), "")
	cOther.Set("userID", u2.ID)
	ListAttachments(cOther)
	if wOther.Code != http.StatusNotFound {
		t.Fatalf("跨用户查 note_id 应 404, got %d", wOther.Code)
	}

	// DELETE 带 exclude_note_id=n1 但仍被 n2 引用 → 409 {ref_count: 1}
	cDel1, wDel1 := newNoteContext(http.MethodDelete, "/api/attachments/"+up.Filename+"?exclude_note_id="+strconv.FormatInt(n1.ID, 10), "")
	cDel1.Params = gin.Params{{Key: "filename", Value: up.Filename}}
	cDel1.Set("userID", u1.ID)
	DeleteAttachment(cDel1)
	if wDel1.Code != http.StatusConflict || !strings.Contains(wDel1.Body.String(), `"ref_count":1`) {
		t.Fatalf("仍被 n2 引用应 409 ref_count=1, got %d body=%s", wDel1.Code, wDel1.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, up.Filename)); err != nil {
		t.Fatalf("409 拒绝后文件应仍存在: %v", err)
	}

	// 非本人删除 → 404
	cDelOther, wDelOther := newNoteContext(http.MethodDelete, "/api/attachments/"+up.Filename+"?force=1", "")
	cDelOther.Params = gin.Params{{Key: "filename", Value: up.Filename}}
	cDelOther.Set("userID", u2.ID)
	DeleteAttachment(cDelOther)
	if wDelOther.Code != http.StatusNotFound {
		t.Fatalf("非本人删除应 404, got %d", wDelOther.Code)
	}

	// force=1 强制删除 → 200 且文件与 DB 行一并清理
	cDelForce, wDelForce := newNoteContext(http.MethodDelete, "/api/attachments/"+up.Filename+"?force=1", "")
	cDelForce.Params = gin.Params{{Key: "filename", Value: up.Filename}}
	cDelForce.Set("userID", u1.ID)
	DeleteAttachment(cDelForce)
	if wDelForce.Code != http.StatusOK {
		t.Fatalf("force=1 应 200, got %d body=%s", wDelForce.Code, wDelForce.Body.String())
	}
	if _, err := os.Stat(filepath.Join(dir, up.Filename)); !os.IsNotExist(err) {
		t.Fatalf("force=1 后物理文件应已删除, err=%v", err)
	}
	_ = n2
}

func TestDownloadFallbackLegacyOriginalNameAndMixedListForNoteSize(t *testing.T) {
	cleanup := setupNoteDB(t)
	defer cleanup()

	u1, err := model.RegisterUser("size_u1", "Passw0rd!2026", "q", "a")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	oldDir := uploadDir
	SetUploadDir(dir)
	defer func() { uploadDir = oldDir }()

	// 1. 历史遗留附件行（original_name=""）：?download=1 应优雅回退到受控文件名
	legacyName := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee.pdf"
	legacyBytes := []byte("%PDF-1.4\n%%EOF\n")
	if err := os.WriteFile(filepath.Join(dir, legacyName), legacyBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if err := model.RecordUpload(legacyName, u1.ID, int64(len(legacyBytes))); err != nil {
		t.Fatal(err)
	}
	recLeg := httptest.NewRecorder()
	cLeg, _ := gin.CreateTestContext(recLeg)
	cLeg.Request = httptest.NewRequest(http.MethodGet, "/uploads/"+legacyName+"?download=1", nil)
	cLeg.Params = gin.Params{{Key: "name", Value: legacyName}}
	cLeg.Set("userID", u1.ID)
	cLeg.Set("role", "user")
	ServeUpload(cLeg)
	if recLeg.Code != http.StatusOK {
		t.Fatalf("legacy download want 200, got %d", recLeg.Code)
	}
	if cd := recLeg.Header().Get("Content-Disposition"); !strings.Contains(cd, `filename="`+legacyName+`"`) || !strings.Contains(cd, "filename*=UTF-8''"+legacyName) {
		t.Fatalf("legacy download Content-Disposition=%q 应回退到 %s", cd, legacyName)
	}

	// 2. 同时上传图片（is_attachment=0）与视频附件（is_attachment=1），验证 ?download=1 及 ListAttachments(note_id) 同时返回两类用于精确计算笔记总大小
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
	imgW := doMultipartUpload(t, u1.ID, "截图.png", pngBytes)
	if imgW.Code != http.StatusOK {
		t.Fatalf("PNG upload failed: %d %s", imgW.Code, imgW.Body.String())
	}
	var imgResp struct {
		Filename string `json:"filename"`
		URL      string `json:"url"`
	}
	_ = json.Unmarshal(imgW.Body.Bytes(), &imgResp)

	// 图片带 ?download=1 也应返回 RFC 5987 attachment + 原始文件名
	recImgDl := httptest.NewRecorder()
	cImgDl, _ := gin.CreateTestContext(recImgDl)
	cImgDl.Request = httptest.NewRequest(http.MethodGet, "/uploads/"+imgResp.Filename+"?download=1", nil)
	cImgDl.Params = gin.Params{{Key: "name", Value: imgResp.Filename}}
	cImgDl.Set("userID", u1.ID)
	cImgDl.Set("role", "user")
	ServeUpload(cImgDl)
	if recImgDl.Code != http.StatusOK {
		t.Fatalf("image ?download=1 want 200, got %d", recImgDl.Code)
	}
	if cd := recImgDl.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, "filename*=UTF-8''%E6%88%AA%E5%9B%BE.png") {
		t.Fatalf("image ?download=1 Content-Disposition=%q 不符 RFC 5987", cd)
	}

	mp4Bytes := append([]byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm'}, bytes.Repeat([]byte("M"), 100)...)
	vidW := doMultipartUpload(t, u1.ID, "演示视频.mp4", mp4Bytes)
	if vidW.Code != http.StatusOK {
		t.Fatalf("MP4 upload failed: %d %s", vidW.Code, vidW.Body.String())
	}
	var vidResp struct {
		Filename string `json:"filename"`
		URL      string `json:"url"`
	}
	_ = json.Unmarshal(vidW.Body.Bytes(), &vidResp)

	noteHTML := `<p><img src="` + imgResp.URL + `"></p><p><span data-type="attachment" data-attachment-src="` + vidResp.URL + `" data-attachment-name="演示视频.mp4" data-attachment-size="` + strconv.Itoa(len(mp4Bytes)) + `" data-attachment-ext=".mp4" data-attachment-mime="video/mp4" data-attachment-display="block" data-attachment-width="560">演示视频.mp4</span></p>`
	note, err := model.CreateNote(u1.ID, "图视笔记", noteHTML, "", 0)
	if err != nil {
		t.Fatal(err)
	}

	cList, wList := newNoteContext(http.MethodGet, "/api/attachments?note_id="+strconv.FormatInt(note.ID, 10), "")
	cList.Set("userID", u1.ID)
	ListAttachments(cList)
	if wList.Code != http.StatusOK {
		t.Fatalf("ListAttachments want 200, got %d body=%s", wList.Code, wList.Body.String())
	}
	var listResp struct {
		Attachments []model.AttachmentItem `json:"attachments"`
	}
	if err := json.Unmarshal(wList.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Attachments) != 2 {
		t.Fatalf("ListAttachments(note_id) 应同时返回图片与附件共 2 项, got %d: %+v", len(listResp.Attachments), listResp.Attachments)
	}
	var sawImg, sawVid bool
	for _, it := range listResp.Attachments {
		if it.Filename == imgResp.Filename && !it.IsAttachment && it.Size == int64(len(pngBytes)) {
			sawImg = true
		}
		if it.Filename == vidResp.Filename && it.IsAttachment && it.Size == int64(len(mp4Bytes)) && it.OriginalName == "演示视频.mp4" {
			sawVid = true
		}
	}
	if !sawImg || !sawVid {
		t.Fatalf("应同时含图片(is_attachment=false)与视频(is_attachment=true): %+v", listResp.Attachments)
	}
}
