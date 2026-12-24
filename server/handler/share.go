package handler

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"stickynote/app"
	"stickynote/logger"
	"stickynote/model"

	"github.com/gin-gonic/gin"
)

func shareNoteByID(c *gin.Context, id int64) (*model.Note, bool) {
	userID, _ := c.Get("userID")
	note, err := model.GetNote(id, userID.(int64))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "笔记不存在"})
		return nil, false
	}
	if locked, lerr := model.FolderLockedForNote(id, userID.(int64), folderGrants(c)); lerr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取笔记失败"})
		return nil, false
	} else if locked {
		respondFolderLocked(c)
		return nil, false
	}
	return note, true
}

func shareNote(c *gin.Context) (*model.Note, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的笔记ID"})
		return nil, false
	}
	return shareNoteByID(c, id)
}

func shareNoteBySyncID(c *gin.Context) (*model.Note, bool) {
	syncID := strings.TrimSpace(c.Param("sync_id"))
	if syncID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的笔记同步标识"})
		return nil, false
	}
	userID, _ := c.Get("userID")
	id, err := model.GetNoteIDBySyncID(syncID, userID.(int64))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "该笔记尚未同步至服务端，请先完成同步后再分享"})
		return nil, false
	}
	return shareNoteByID(c, id)
}

type createShareRequest struct {
	ExpiresInDays           int  `json:"expires_in_days"`
	AllowAttachmentDownload bool `json:"allow_attachment_download"`
}

func createShareForNote(c *gin.Context, note *model.Note) {
	if note.IsEncrypted {
		c.JSON(http.StatusBadRequest, gin.H{"error": "加密笔记不支持分享链接"})
		return
	}
	var req createShareRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数错误"})
		return
	}
	share, token, err := model.CreateNoteShare(note.UserID, note.ID, req.ExpiresInDays, req.AllowAttachmentDownload)
	if err != nil {
		if errors.Is(err, model.ErrShareDisabled) {
			c.JSON(http.StatusForbidden, gin.H{"error": "管理员已关闭分享链接功能"})
			return
		}
		if errors.Is(err, model.ErrShareEncrypted) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "加密笔记不支持分享链接"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建分享链接失败"})
		return
	}
	logger.AuditEvent("share_create", strconv.FormatInt(note.UserID, 10), c.ClientIP(), "success",
		"note="+strconv.FormatInt(note.ID, 10)+" share="+strconv.FormatInt(share.ID, 10))
	c.JSON(http.StatusCreated, gin.H{
		"id":                        share.ID,
		"token":                     token,
		"path":                      "/share?t=" + token,
		"allow_attachment_download": share.AllowAttachmentDownload,
		"expires_at":                share.ExpiresAt,
		"created_at":                share.CreatedAt,
	})
}

func CreateNoteShare(c *gin.Context) {
	note, ok := shareNote(c)
	if !ok {
		return
	}
	createShareForNote(c, note)
}

func CreateNoteShareBySyncID(c *gin.Context) {
	note, ok := shareNoteBySyncID(c)
	if !ok {
		return
	}
	createShareForNote(c, note)
}

func listSharesForNote(c *gin.Context, note *model.Note) {
	items, err := model.ListNoteShares(note.UserID, note.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取分享链接失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"shares": items})
}

func ListNoteShares(c *gin.Context) {
	note, ok := shareNote(c)
	if !ok {
		return
	}
	listSharesForNote(c, note)
}

func ListNoteSharesBySyncID(c *gin.Context) {
	note, ok := shareNoteBySyncID(c)
	if !ok {
		return
	}
	listSharesForNote(c, note)
}

func revokeShareForNote(c *gin.Context, note *model.Note) {
	shareID, err := strconv.ParseInt(c.Param("share_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的分享链接ID"})
		return
	}
	if err := model.RevokeNoteShare(note.UserID, note.ID, shareID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "分享链接不存在或已撤销"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "撤销分享链接失败"})
		return
	}
	logger.AuditEvent("share_revoke", strconv.FormatInt(note.UserID, 10), c.ClientIP(), "success",
		"note="+strconv.FormatInt(note.ID, 10)+" share="+strconv.FormatInt(shareID, 10))
	c.JSON(http.StatusOK, gin.H{"message": "已撤销"})
}

func RevokeNoteShare(c *gin.Context) {
	note, ok := shareNote(c)
	if !ok {
		return
	}
	revokeShareForNote(c, note)
}

func RevokeNoteShareBySyncID(c *gin.Context) {
	note, ok := shareNoteBySyncID(c)
	if !ok {
		return
	}
	revokeShareForNote(c, note)
}

// GetSharedNote 公开只读端点：凭 token 访问，不需要登录。
func GetSharedNote(c *gin.Context) {
	c.Header("X-Robots-Tag", "noindex, nofollow")
	c.Header("Cache-Control", "no-store")
	note, err := model.ResolveShareToken(c.Param("token"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "分享链接不存在、已过期或已撤销"})
		return
	}
	c.JSON(http.StatusOK, note)
}

// ListUserShares GET /api/shares（个人中心【我的分享】）：列出当前用户所有正在生效中的分享链接。
func ListUserShares(c *gin.Context) {
	uid := c.GetInt64("userID")
	items, err := model.ListActiveUserShares(uid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "获取我的分享列表失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"shares": items})
}

type updateShareRequest struct {
	AllowAttachmentDownload bool `json:"allow_attachment_download"`
}

// UpdateUserShare PATCH /api/shares/:share_id：实时修改分享链接的附件下载权限。
func UpdateUserShare(c *gin.Context) {
	uid := c.GetInt64("userID")
	shareID, err := strconv.ParseInt(c.Param("share_id"), 10, 64)
	if err != nil || shareID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的分享链接ID"})
		return
	}
	var req updateShareRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数错误"})
		return
	}
	if err := model.UpdateUserShareAttachmentDownload(uid, shareID, req.AllowAttachmentDownload); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "分享链接不存在、已过期或已撤销"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "更新分享设置失败"})
		return
	}
	logger.AuditEvent("share_update", strconv.FormatInt(uid, 10), c.ClientIP(), "success",
		"share="+strconv.FormatInt(shareID, 10)+" allow_dl="+strconv.FormatBool(req.AllowAttachmentDownload))
	c.JSON(http.StatusOK, gin.H{
		"id":                        shareID,
		"allow_attachment_download": req.AllowAttachmentDownload,
	})
}

// RevokeUserShare DELETE /api/shares/:share_id：个人中心【我的分享】立即撤销分享。
func RevokeUserShare(c *gin.Context) {
	uid := c.GetInt64("userID")
	shareID, err := strconv.ParseInt(c.Param("share_id"), 10, 64)
	if err != nil || shareID <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的分享链接ID"})
		return
	}
	if err := model.RevokeUserShare(uid, shareID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "分享链接不存在或已撤销"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "撤销分享链接失败"})
		return
	}
	logger.AuditEvent("share_revoke", strconv.FormatInt(uid, 10), c.ClientIP(), "success",
		"share="+strconv.FormatInt(shareID, 10))
	c.JSON(http.StatusOK, gin.H{"message": "已撤销"})
}

var (
	reSpanTag      = regexp.MustCompile(`(?is)<span\b[^>]*>`)
	reBlockDisplay = regexp.MustCompile(`(?i)\bdata-attachment-display\s*=\s*["']block["']`)
)

func hasUploadRefToken(text, name string) bool {
	needle := "/uploads/" + name
	idx := 0
	for {
		pos := strings.Index(text[idx:], needle)
		if pos < 0 {
			return false
		}
		after := idx + pos + len(needle)
		if after >= len(text) {
			return true
		}
		ch := text[after]
		if !((ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '.' || ch == '-' || ch == '_') {
			return true
		}
		idx = after
	}
}

func noteHasBlockVideo(content, name string) bool {
	for _, tag := range reSpanTag.FindAllString(content, -1) {
		if hasUploadRefToken(tag, name) && reBlockDisplay.MatchString(tag) {
			return true
		}
	}
	return false
}

// ServeSharedUpload GET /api/share/:token/uploads/:name（公开受控媒体/附件访问端点）。
// 严格校验：1) token 有效未撤销未过期且笔记/夹未加密；2) :name 确属该笔记引用；
// 3) 权限矩阵：图片始终放行；平铺视频(display=block)始终放行播放与下载；
// 其余附件（含胶囊视频）实时校验 share.AllowAttachmentDownload。
func ServeSharedUpload(c *gin.Context) {
	c.Header("X-Robots-Tag", "noindex, nofollow")
	note, err := model.ResolveShareTokenReadOnly(c.Param("token"))
	if err != nil {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusNotFound, gin.H{"error": "分享链接不存在、已过期或已撤销"})
		return
	}
	name := c.Param("name")
	path, ok := resolveSafeUploadPath(name)
	if !ok || !hasUploadRefToken(note.Content, name) {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	rec, _ := model.GetUploadRecord(name)
	ext := strings.ToLower(filepath.Ext(name))
	canonicalMIME, isAttByExt, knownExt := app.CanonicalUploadMIME(ext)
	isAttachment := isAttByExt || (rec != nil && rec.IsAttachment) || !knownExt

	// 1. 正文图片：始终允许加载显示
	if !isAttachment {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("Cache-Control", "private, max-age=300")
		c.File(path)
		return
	}

	// 2. 平铺视频（display="block"）：始终允许流式播放（?preview=1 Range 206）与原文件名下载（?download=1）
	isBlockVideo := app.IsVideoAttachmentExt(ext) && noteHasBlockVideo(note.Content, name)
	if isBlockVideo {
		if c.Query("check") == "1" {
			c.Header("Cache-Control", "no-store")
			c.JSON(http.StatusOK, gin.H{"allowed": true})
			return
		}
		serveAttachmentFileWithCache(c, path, name, ext, canonicalMIME, rec, "no-store")
		return
	}

	// 3. 其余附件（含胶囊状态视频）：实时校验 allow_attachment_download
	if !note.AllowAttachmentDownload {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusForbidden, gin.H{
			"error": "此文档禁止下载附件。",
			"code":  "SHARE_ATTACHMENT_DOWNLOAD_DISABLED",
		})
		return
	}
	if c.Query("check") == "1" {
		c.Header("Cache-Control", "no-store")
		c.JSON(http.StatusOK, gin.H{"allowed": true})
		return
	}
	serveAttachmentFileWithCache(c, path, name, ext, canonicalMIME, rec, "no-store")
}
