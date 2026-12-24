package handler

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"stickynote/app"
	"stickynote/model"
)

const attachmentPreviewSandboxCSP = "sandbox; default-src 'none'; object-src 'none'"

// ListAttachments GET /api/attachments（支持可选 ?note_id=ID，校验笔记归属）。
func ListAttachments(c *gin.Context) {
	uid := c.GetInt64("userID")
	var noteID *int64
	if raw := strings.TrimSpace(c.Query("note_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的笔记 ID"})
			return
		}
		noteID = &id
	}
	items, err := app.NewUploadService(uploadDir).ListAttachments(uid, noteID)
	if err != nil {
		if errors.Is(err, app.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "笔记不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取附件列表失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"attachments": items})
}

// DeleteAttachment DELETE /api/attachments/:filename（支持 ?exclude_note_id=ID 与 ?force=1）。
// 若仍被其他笔记引用且未传 force=1，返回 409 {error, ref_count}。
func DeleteAttachment(c *gin.Context) {
	uid := c.GetInt64("userID")
	filename := c.Param("filename")

	var excludeNoteID *int64
	if raw := strings.TrimSpace(c.Query("exclude_note_id")); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "无效的 exclude_note_id"})
			return
		}
		excludeNoteID = &id
	}
	force := c.Query("force") == "1" || strings.EqualFold(c.Query("force"), "true")

	refCount, err := app.NewUploadService(uploadDir).DeleteAttachment(uid, filename, excludeNoteID, force)
	if err != nil {
		switch {
		case errors.Is(err, app.ErrAttachmentNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "附件不存在"})
		case errors.Is(err, app.ErrAttachmentReferenced):
			c.JSON(http.StatusConflict, gin.H{
				"error":     "该附件仍被其他笔记引用，确认后可强制删除",
				"ref_count": refCount,
			})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "删除附件失败"})
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "删除成功", "filename": filename})
}

// serveAttachmentFile 按安全下载/沙箱预览/Range 流媒体契约输出非图片附件。
//   - 默认与 ?download=1：强制 attachment 下载（application/octet-stream + nosniff + private 缓存）。
//   - ?preview=1：
//   - PDF 与文本/数据类强制 CSP sandbox + nosniff + 规范 MIME + inline；
//   - 音视频返回规范 MIME + Accept-Ranges: bytes + http.ServeContent（原生支持 Range / HTTP 206）；
//   - 其余容器（Office/压缩包）保持沙箱头与附件下载语义供前端客户端解析或下载。
//
// 预留扩展点（v1 明确禁用）：未来如需支持分享态受控附件访问，可新增独立分享鉴权端点
// （按 share token + note_uploads 绑定关系校验，不放宽 /uploads/:name 的 RequireAuth 守卫）。
func serveAttachmentFile(c *gin.Context, path, name, ext, canonicalMIME string, rec *model.UploadMeta) {
	serveAttachmentFileWithCache(c, path, name, ext, canonicalMIME, rec, "private, max-age=3600")
}

func serveAttachmentFileWithCache(c *gin.Context, path, name, ext, canonicalMIME string, rec *model.UploadMeta, cacheControl string) {
	f, err := os.Open(path)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	downloadName := name
	if rec != nil && strings.TrimSpace(rec.OriginalName) != "" {
		downloadName = app.SanitizeOriginalFilename(rec.OriginalName, name)
	}

	preview := c.Query("preview") == "1" || strings.EqualFold(c.Query("preview"), "true")
	download := c.Query("download") == "1" || strings.EqualFold(c.Query("download"), "true")

	c.Header("X-Content-Type-Options", "nosniff")
	if cacheControl != "" {
		c.Header("Cache-Control", cacheControl)
	}

	if !preview || download {
		c.Header("Content-Type", "application/octet-stream")
		c.Header("Content-Disposition", formatContentDisposition("attachment", downloadName))
		http.ServeContent(c.Writer, c.Request, downloadName, st.ModTime(), f)
		return
	}

	if canonicalMIME == "" {
		canonicalMIME = "application/octet-stream"
	}

	if app.IsSandboxPreviewExt(ext) {
		c.Header("Content-Security-Policy", attachmentPreviewSandboxCSP)
		c.Header("Content-Type", canonicalMIME)
		c.Header("Content-Disposition", formatContentDisposition("inline", downloadName))
		http.ServeContent(c.Writer, c.Request, downloadName, st.ModTime(), f)
		return
	}

	if app.IsMediaAttachmentExt(ext) {
		c.Header("Content-Type", canonicalMIME)
		c.Header("Accept-Ranges", "bytes")
		c.Header("Content-Disposition", formatContentDisposition("inline", downloadName))
		http.ServeContent(c.Writer, c.Request, downloadName, st.ModTime(), f)
		return
	}

	c.Header("Content-Security-Policy", attachmentPreviewSandboxCSP)
	c.Header("Content-Type", canonicalMIME)
	c.Header("Content-Disposition", formatContentDisposition("attachment", downloadName))
	http.ServeContent(c.Writer, c.Request, downloadName, st.ModTime(), f)
}

func formatContentDisposition(disposition, filename string) string {
	fallback := strings.Map(func(r rune) rune {
		if r >= 0x20 && r < 0x7f && r != '"' && r != '\\' && r != ';' {
			return r
		}
		return -1
	}, filename)
	if fallback == "" || strings.HasPrefix(fallback, ".") {
		fallback = "download" + fallback
	}
	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, disposition, fallback, url.PathEscape(filename))
}
