package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"stickynote/app"
	"stickynote/logger"
	"stickynote/model"
)

var uploadDir string

func SetUploadDir(dir string) {
	uploadDir = dir
}

// uploadLocks per-user 上传互斥锁（v21.58 F-06）：消除「检查配额→写文件→落库」
// 之间的并发竞态——两个并发上传同时读到剩余配额、双双放行会突破配额上限。
// v21.70 P3-01：改 sync.Map（免显式锁）+ 提供 releaseUserUploadLock 供删除用户时回收。
var uploadLocks sync.Map // map[int64]*sync.Mutex

func userUploadLock(uid int64) *sync.Mutex {
	v, _ := uploadLocks.LoadOrStore(uid, &sync.Mutex{})
	return v.(*sync.Mutex)
}

// releaseUserUploadLock 删除用户后回收其上传锁（v21.70 P3-01），避免 map 项永久累积。
func releaseUserUploadLock(uid int64) {
	uploadLocks.Delete(uid)
}

func Upload(c *gin.Context) {
	maxMB := model.GetUploadMaxMB()
	file, err := c.FormFile("file")
	if err != nil {
		// v21.107 P1-13：区分「body 超网关上限被截断」与「未发文件」——
		// 此前两类混报「未选择文件」，大文件用户看到莫名其妙的文案。
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"error": fmt.Sprintf("文件过大：超过服务器接收上限（单文件最大 %dMB），请压缩后再上传", maxMB),
			})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "未选择文件"})
		return
	}

	// 动态单文件大小上限：configs.max_attachment_mb（1~512MB，默认 30MB）
	if file.Size > int64(maxMB)*1024*1024 {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("文件超过大小限制（%dMB）", maxMB)})
		return
	}

	// 扩展名严格白名单（图片 + 允许的通用附件；共享单一事实源 app.IsAllowedUploadExt）
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !app.IsAllowedUploadExt(ext) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的文件格式，仅支持常见图片、文档、文本、压缩包与音视频附件"})
		return
	}

	// magic number / 文本安全抽检 + 图片零重编码尺寸头校验
	fh, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "文件读取失败"})
		return
	}
	// defer 兜底：未来在本函数内新增提前 return 也不会泄漏句柄（v18.3）
	defer fh.Close()
	mimeType, isAttachment, verr := app.ValidateUploadStream(ext, fh)
	if verr != nil {
		switch {
		case errors.Is(verr, app.ErrImageTooLargeDim):
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("图片分辨率过大（单边上限 %dpx），已拒绝", app.MaxImageDimension)})
		case errors.Is(verr, app.ErrImageCorrupt):
			c.JSON(http.StatusBadRequest, gin.H{"error": "图片文件已损坏或格式异常，已拒绝"})
		default:
			if app.IsAllowedImageExt(ext) {
				c.JSON(http.StatusBadRequest, gin.H{"error": "文件内容与图片格式不符，已拒绝"})
			} else {
				c.JSON(http.StatusBadRequest, gin.H{"error": "文件内容与扩展名不符或包含不安全二进制头，已拒绝"})
			}
		}
		return
	}

	// 生成唯一文件名并清洗原始展示名
	filename := uuid.New().String() + ext
	safeOriginal := app.SanitizeOriginalFilename(file.Filename, filename)
	savePath := filepath.Join(uploadDir, filename)

	// v21.58 F-06：per-user 互斥锁串行化「配额检查→写文件→落库」，
	// 消除两个并发上传同时读到剩余配额、双双放行突破配额的竞态。
	var unlock func()
	if userID, exists := c.Get("userID"); exists {
		mu := userUploadLock(userID.(int64))
		mu.Lock()
		unlock = mu.Unlock
	}
	if unlock != nil {
		defer unlock()
	}

	// 每用户存储总配额（v18.7）：configs.max_storage_mb_per_user（默认 1024MB，0=不限）。
	// v18.5 的 uploads 归属表让 SUM(size) 成为可能——单文件限大小，总量限配额。
	if userID, exists := c.Get("userID"); exists {
		limitMB := 1024
		if v, err := model.GetConfig("max_storage_mb_per_user"); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n >= 0 {
				limitMB = n
			}
		}
		if limitMB > 0 {
			if used, err := model.SumUploadSizeByUser(userID.(int64)); err == nil && used+file.Size > int64(limitMB)*1024*1024 {
				c.JSON(http.StatusForbidden, gin.H{"error": fmt.Sprintf("存储空间不足：每用户上限 %dMB，请先在笔记中清理不再需要的附件或图片", limitMB)})
				return
			}
		}
	}

	// P1 批次3（ADR-003 R2）：落盘即流式计算服务端权威 sha256。
	// file.Open() 返回全新只读流（magic 嗅探消耗的前缀不影响此处全量拷贝）。
	src2, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "文件读取失败"})
		return
	}
	defer src2.Close()
	if err := os.MkdirAll(uploadDir, 0700); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "文件保存失败"})
		return
	}
	dst, err := os.OpenFile(savePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "文件保存失败"})
		return
	}
	hasher := sha256.New()
	_, cpErr := io.Copy(io.MultiWriter(dst, hasher), src2)
	closeErr := dst.Close()
	if cpErr != nil || closeErr != nil {
		_ = os.Remove(savePath)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "文件保存失败"})
		return
	}
	contentSHA := hex.EncodeToString(hasher.Sum(nil))

	// 落库归属与附件元数据；失败回滚删文件，绝不留无主孤儿。
	if userID, exists := c.Get("userID"); exists {
		if err := model.RecordUploadWithMeta(filename, userID.(int64), file.Size, contentSHA, safeOriginal, mimeType, ext, isAttachment); err != nil {
			logger.Error("Upload: record upload failed for %s: %v", filename, err)
			_ = os.Remove(savePath)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "记录上传文件失败"})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"url":           "/uploads/" + filename,
		"filename":      filename,
		"original_name": safeOriginal,
		"size":          file.Size,
		"mime_type":     mimeType,
		"ext":           ext,
		"is_attachment": isAttachment,
	})
	logger.Info("Upload: saved as %s (attachment=%v)", filename, isAttachment)
}

// SaveUploadedImageBytes 将内存中已解码的图片字节按与 Upload 完全一致的安全链与配额落盘。
// 供 Markdown/HTML 导入提取内嵌 Base64 图片复用（含动图 GIF/WebP/APNG）。
func SaveUploadedImageBytes(userID int64, ext string, data []byte) (filename, url string, err error) {
	if uploadDir == "" {
		return "", "", errors.New("upload dir not configured")
	}
	maxMB := model.GetUploadMaxMB()
	if maxMB > 0 && int64(len(data)) > int64(maxMB)*1024*1024 {
		return "", "", fmt.Errorf("文件超过大小限制（%dMB）", maxMB)
	}
	ext = strings.ToLower(ext)
	mimeType, err := app.ValidateImageBytes(ext, data)
	if err != nil {
		return "", "", err
	}

	mu := userUploadLock(userID)
	mu.Lock()
	defer mu.Unlock()

	limitMB := 1024
	if v, cerr := model.GetConfig("max_storage_mb_per_user"); cerr == nil {
		if n, perr := strconv.Atoi(strings.TrimSpace(v)); perr == nil && n >= 0 {
			limitMB = n
		}
	}
	if limitMB > 0 {
		if used, uerr := model.SumUploadSizeByUser(userID); uerr == nil && used+int64(len(data)) > int64(limitMB)*1024*1024 {
			return "", "", model.ErrQuotaExceeded
		}
	}

	if err := os.MkdirAll(uploadDir, 0700); err != nil {
		return "", "", err
	}
	filename = uuid.New().String() + ext
	savePath := filepath.Join(uploadDir, filename)
	if err := os.WriteFile(savePath, data, 0600); err != nil {
		return "", "", err
	}
	sum := sha256.Sum256(data)
	contentSHA := hex.EncodeToString(sum[:])
	if err := model.RecordUploadWithMeta(filename, userID, int64(len(data)), contentSHA, filename, mimeType, ext, false); err != nil {
		_ = os.Remove(savePath)
		return "", "", err
	}
	return filename, "/uploads/" + filename, nil
}

// RollbackUploadedFiles 在导入建笔记失败时清理本次已落盘的附件文件与 uploads 归属行，杜绝孤儿残留。
func RollbackUploadedFiles(userID int64, filenames []string) {
	for _, name := range filenames {
		safe := filepath.Base(name)
		if safe == "" || safe == "." || safe == ".." {
			continue
		}
		if uploadDir != "" {
			_ = os.Remove(filepath.Join(uploadDir, safe))
		}
		_ = model.DeleteUploadByFilename(safe, userID)
	}
}

// resolveSafeUploadPath 校验上传文件名安全性（防路径穿越、符号链接与逃逸）并返回可读路径。
func resolveSafeUploadPath(name string) (string, bool) {
	if strings.Contains(name, "/") || strings.Contains(name, "\\") || name == "" || name == "." || name == ".." {
		return "", false
	}
	path := filepath.Join(uploadDir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return "", false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		logger.Info("ServeUpload: symlink refused for %s", name)
		return "", false
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", false
	}
	realPath, err = filepath.Abs(realPath)
	if err != nil {
		return "", false
	}
	uploadReal, err := filepath.EvalSymlinks(uploadDir)
	if err != nil {
		uploadReal = uploadDir
	}
	uploadAbs, err := filepath.Abs(uploadReal)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(uploadAbs, realPath)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		logger.Info("ServeUpload: path escape refused for %s (resolved: %s)", name, realPath)
		return "", false
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return "", false
	}
	return path, true
}

// ServeUpload 受保护的文件访问（v20.7），替代旧 /uploads 公开静态路由。
func ServeUpload(c *gin.Context) {
	name := c.Param("name")
	path, ok := resolveSafeUploadPath(name)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
		return
	}

	// 文件归属校验（v20.8 审计修复）：防止已登录用户通过 UUID 猜测访问他人上传文件。
	// 管理员可跨用户访问（便于排查），非本人且非管理员返回 404。
	// v21.67 P1-03：改为 fail-closed——owner==0（无 uploads 归属记录，可能为已删用户
	// 残留文件）也拒绝访问，杜绝「删用户后文件删除失败仍可被其他登录用户访问」。
	rec, _ := model.GetUploadRecord(name)
	if userID, exists := c.Get("userID"); exists {
		uid := userID.(int64)
		var owner int64
		if rec != nil {
			owner = rec.UserID
		}
		isAdmin := false
		if role, ok := c.Get("role"); ok && role.(string) == "admin" {
			isAdmin = true
		}
		if !isAdmin && (owner == 0 || owner != uid) {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
	}

	ext := strings.ToLower(filepath.Ext(name))
	canonicalMIME, isAttByExt, knownExt := app.CanonicalUploadMIME(ext)
	isAttachment := isAttByExt || (rec != nil && rec.IsAttachment) || !knownExt
	forceDownload := c.Query("download") == "1" || strings.EqualFold(c.Query("download"), "true")
	if isAttachment || forceDownload {
		serveAttachmentFile(c, path, name, ext, canonicalMIME, rec)
		return
	}

	c.Header("X-Content-Type-Options", "nosniff")
	c.File(path)
}
