package handler

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/microcosm-cc/bluemonday"
	"stickynote/app"
	"stickynote/database"
	"stickynote/logger"
	"stickynote/model"
	"stickynote/notetext"
)

// 本文件原持有「文件 → 笔记」的全部转换实现（标题提取/消毒、md/txt/html → HTML、
// GFM 任务清单直构）。v21.140 起转换与消毒实现下沉到零 gin 依赖的 `stickynote/notetext`，
// 使**桌面离线导入**能复用同一套规则（见 desktop/import_bindings.go）。
// handler 侧保留 ImportFile 的传输层职责（multipart 解析、大小闸门、配额、落库事件）
// 与同名薄封装，既有调用点与单测零改动。

// importNoteResponse 在保留 model.Note 顶层全部字段完全兼容的前提下，透出内嵌图片统计。
type importNoteResponse struct {
	*model.Note
	ImportedImages int `json:"imported_images,omitempty"`
	SkippedImages  int `json:"skipped_images,omitempty"`
}

// ImportFile 导入文本文件（.md/.txt/.html/.htm）为笔记。
func ImportFile(c *gin.Context) {
	userID, _ := c.Get("userID")
	uid := userID.(int64)

	file, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择文件"})
		return
	}
	defer file.Close()

	if !notetext.AllowedExt(notetext.ExtOf(header.Filename)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "仅支持 .md / .txt / .html / .htm 文件"})
		return
	}

	// v2.2.1：Web 端「导入落当前文件夹」；v2.7.5：显式兼容 "default"（与 ListNotes 及桌面端口径一致，
	// 修复 Web 端在「我的笔记」视图导入报「无效的文件夹参数」），且前置校验避免非法请求产生多余磁盘 IO。
	// 语义：缺失/空/"0"/"default" → nil（默认文件夹）；非数字/负数 → 400 fail-closed。
	var folderID *int64
	if v := strings.TrimSpace(c.Request.FormValue("folder_id")); v != "" {
		if !strings.EqualFold(v, "default") {
			n, ferr := strconv.ParseInt(v, 10, 64)
			if ferr != nil || n < 0 {
				c.JSON(http.StatusBadRequest, gin.H{"error": "无效的文件夹参数"})
				return
			}
			if n > 0 {
				folderID = &n
			}
		}
	}
	if folderID != nil && folderRequiresUnlock(c, *folderID) {
		respondFolderLocked(c)
		return
	}

	// 动态传输上限：跟随 max_note_content_kb（范围 16MB~128MB，X=0 时 100MB）。
	// v2.7.5：先按传输上限读取原始文件并解包内嵌 Base64 图片落盘，再对最终正文 HTML 校验 max_note_content_kb，
	// 避免正文仅数 KB 但内嵌数 MB 静/动图的 Markdown 文档在解包前被误拒。
	maxImportSize := importSizeLimit()
	raw, err := io.ReadAll(io.LimitReader(file, maxImportSize+1))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "读取文件失败"})
		return
	}
	if int64(len(raw)) > maxImportSize {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": fmt.Sprintf("导入文件过大，上限 %dMB", maxImportSize/(1<<20))})
		return
	}

	// 转换、内嵌 Base64 图片解包落盘与白名单消毒全部委托 notetext（与桌面离线导入同实现）。
	var saver notetext.EmbeddedImageSaver
	if uploadDir != "" {
		saver = func(ext string, data []byte) (string, string, error) {
			fname, u, serr := SaveUploadedImageBytes(uid, ext, data)
			return u, fname, serr
		}
	}
	res, cerr := notetext.ConvertWithImages(header.Filename, raw, saver)
	if cerr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "仅支持 .md / .txt / .html / .htm 文件"})
		return
	}

	// 解包后校验最终正文大小与 max_note_content_kb 一致（0=不限）；超限则回滚已写附件。
	maxKB := getMaxImportKB()
	if maxKB > 0 && len(res.HTML) > maxKB*1024 {
		RollbackUploadedFiles(uid, res.SavedFiles)
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("正文内容过大，限制 %dKB（与单篇笔记上限一致）", maxKB)})
		return
	}

	// v21.58 P1：导入与创建笔记一致受配额约束（max_notes_per_user，事务内判断）
	// v21.66 P1-5：n >= 0 与 note.go 对齐，0 = 不限（此前 n > 0 使 0 被误判为默认 1000）
	limit := 1000
	if v, err := model.GetConfig("max_notes_per_user"); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 {
			limit = n
		}
	}
	// P2 批次1（§129 门禁）：导入也是建笔记——委托 app Facade 同产 ChangeLog CREATE 事件
	// （否则导入的笔记永远进不了同步事件流，桌面端 pull 不可见）。
	// v2.2.1：folderID 透传（归属校验在 app 层，ErrInvalidFolder 同 note.go 口径）。
	note, err := app.NewServerNoteService(limit).CreateNote(uid, res.Title, res.HTML, "", folderID)
	if err != nil {
		RollbackUploadedFiles(uid, res.SavedFiles)
		if errors.Is(err, model.ErrQuotaExceeded) {
			c.JSON(http.StatusForbidden, gin.H{"error": fmt.Sprintf("已达到笔记数量上限（%d 篇），请先清理不需要的笔记", limit)})
			return
		}
		if errors.Is(err, model.ErrInvalidFolder) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "文件夹不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建笔记失败"})
		return
	}

	c.JSON(http.StatusCreated, importNoteResponse{
		Note:           note,
		ImportedImages: res.SavedImages,
		SkippedImages:  res.SkippedImages,
	})
}

// getMaxImportKB 读取 max_note_content_kb 配置，0 表示不限制。
func getMaxImportKB() int {
	var val string
	if err := database.DB.QueryRow("SELECT value FROM configs WHERE key = 'max_note_content_kb'").Scan(&val); err != nil {
		logger.Error("getMaxImportKB: read config: %v", err) // v21.58 F-16
		return 0
	}
	var kb int
	fmt.Sscanf(val, "%d", &kb)
	return kb
}

// importSizeLimit 导入文件硬上限（v21.55）：跟随 max_note_content_kb 配置。
// 换算规则已下沉 notetext.SizeLimitForConfig（桌面离线导入共用同一上限，避免两端不一致）。
func importSizeLimit() int64 {
	return notetext.SizeLimitForConfig(getMaxImportKB())
}

// sanitizeHTML 对 HTML 做 bluemonday 消毒（UGCPolicy，供非笔记场景使用；笔记内容走
// sanitizeNoteContent 的专用白名单）。
var htmlSanitizer = bluemonday.UGCPolicy()

func sanitizeHTML(text string) string {
	return htmlSanitizer.Sanitize(text)
}

// ---- 以下为搬移后保留的同名薄封装（既有单测直接调用，保持零改动）----

// extractTitle 从文件名中提取默认标题（去扩展名）。
func extractTitle(text string, filename string) string {
	return notetext.ExtractTitle(text, filename)
}

// txtToHTML 纯文本 → 每行一个 <p>，空行保留空段落（v2.2.1 逐行成段）。
func txtToHTML(text string) string {
	return notetext.TextToHTML(text)
}

// escapeHTML 最小 HTML 转义（& < >）。
func escapeHTML(s string) string {
	return notetext.EscapeHTML(s)
}

// mdToHTML 把 Markdown 渲染为 HTML（含 GFM 任务清单直构）。
func mdToHTML(text string) string {
	return notetext.MarkdownToHTML(text)
}
