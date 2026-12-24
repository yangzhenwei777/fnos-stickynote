package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"stickynote/model"

	"github.com/google/uuid"
)

// upload_service.go — 附件落盘与管理门面（供桌面端与服务端共用同一套校验、落盘、查询与删除口径）。
// 校验链与服务端 handler/upload.go 逐项对齐：扩展名白名单 → magic number / 尺寸头校验 →
// 单文件大小帽（动态读取 max_attachment_mb）→ 写盘（0600，UUID 受控文件名）→
// RecordUploadWithMeta 归属落库，落库失败回滚删文件（v21.58 F-08）。

var (
	ErrFileTypeRejected     = errors.New("file type rejected")
	ErrAttachmentNotFound   = errors.New("attachment not found")
	ErrAttachmentReferenced = errors.New("attachment is still referenced")
)

// allowedExts 转发至共享单一事实源 AllowedUploadExts（见 image_validate.go）。
var allowedExts = AllowedUploadExts

// UploadResult 上传落盘后的统一返回结构（与 POST /api/upload 响应字段 1:1 对齐）。
type UploadResult struct {
	URL          string `json:"url"`
	Filename     string `json:"filename"`
	OriginalName string `json:"original_name"`
	Size         int64  `json:"size"`
	MimeType     string `json:"mime_type"`
	Ext          string `json:"ext"`
	IsAttachment bool   `json:"is_attachment"`
	SHA256       string `json:"sha256,omitempty"`
}

type UploadService struct {
	Dir       string // 附件目录（桌面 = profile uploads/；服务端注入 UPLOAD_DIR）
	MaxFileMB int    // <=0 时动态读取 model.GetUploadMaxMB()；>0 时按显式上限覆盖（测试用）
}

func NewUploadService(dir string) *UploadService {
	return &UploadService{Dir: dir}
}

func (u *UploadService) effectiveMaxMB() int {
	if u.MaxFileMB > 0 {
		return u.MaxFileMB
	}
	return model.GetUploadMaxMB()
}

// SaveBytes 兼容旧签名的上传落盘方法（支持图片与允许的通用附件），返回受控文件名与 /uploads/<name>。
func (u *UploadService) SaveBytes(userID int64, originalName string, data []byte) (filename, url string, err error) {
	res, err := u.SaveUploadBytes(userID, originalName, data)
	if err != nil {
		return "", "", err
	}
	return res.Filename, res.URL, nil
}

// SaveUploadBytes 统一校验并落盘图片或通用附件，返回完整 UploadResult 元数据。
func (u *UploadService) SaveUploadBytes(userID int64, originalName string, data []byte) (*UploadResult, error) {
	maxMB := u.effectiveMaxMB()
	if maxMB > 0 && int64(len(data)) > int64(maxMB)*1024*1024 {
		return nil, fmt.Errorf("文件超过大小限制（%dMB）", maxMB)
	}
	ext := strings.ToLower(filepath.Ext(originalName))
	mimeType, isAttachment, err := ValidateUploadBytes(ext, data)
	if err != nil {
		return nil, err
	}
	return u.persistValidatedBytes(userID, originalName, ext, mimeType, isAttachment, data)
}

// SaveAttachmentBytes 仅接受允许的非图片通用附件，校验并落盘返回完整 UploadResult 元数据。
func (u *UploadService) SaveAttachmentBytes(userID int64, originalName string, data []byte) (*UploadResult, error) {
	maxMB := u.effectiveMaxMB()
	if maxMB > 0 && int64(len(data)) > int64(maxMB)*1024*1024 {
		return nil, fmt.Errorf("文件超过大小限制（%dMB）", maxMB)
	}
	ext := strings.ToLower(filepath.Ext(originalName))
	mimeType, err := ValidateAttachmentBytes(ext, data)
	if err != nil {
		return nil, err
	}
	return u.persistValidatedBytes(userID, originalName, ext, mimeType, true, data)
}

func (u *UploadService) persistValidatedBytes(userID int64, originalName, ext, mimeType string, isAttachment bool, data []byte) (*UploadResult, error) {
	filename := uuid.New().String() + ext
	safeOriginal := SanitizeOriginalFilename(originalName, filename)
	if err := os.MkdirAll(u.Dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(u.Dir, filename)
	if err := os.WriteFile(path, data, 0600); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	if userID > 0 {
		if err := model.RecordUploadWithMeta(filename, userID, int64(len(data)), sha, safeOriginal, mimeType, ext, isAttachment); err != nil {
			_ = os.Remove(path)
			return nil, err
		}
	}
	return &UploadResult{
		URL:          "/uploads/" + filename,
		Filename:     filename,
		OriginalName: safeOriginal,
		Size:         int64(len(data)),
		MimeType:     mimeType,
		Ext:          ext,
		IsAttachment: isAttachment,
		SHA256:       sha,
	}, nil
}

// ReadStored 供 LocalTransport/预览读取：拒绝分隔符与符号链接（ServeUpload 同源守卫）。
func (u *UploadService) ReadStored(name string) ([]byte, string, error) {
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) {
		return nil, "", errors.New("invalid name")
	}
	path := filepath.Join(u.Dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, "", errors.New("refuse symlink")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	ext := strings.ToLower(filepath.Ext(name))
	mime, _, ok := CanonicalUploadMIME(ext)
	if !ok {
		mime = "application/octet-stream"
	}
	return data, mime, nil
}

// ListAttachments 返回当前用户的附件列表；noteID 非 nil 时仅返回该笔记引用项（校验归属）。
func (u *UploadService) ListAttachments(userID int64, noteID *int64) ([]model.AttachmentItem, error) {
	items, err := model.ListAttachmentsByUser(userID, noteID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	for i := range items {
		if items[i].MimeType == "" || items[i].MimeType == "application/octet-stream" {
			if m, _, ok := CanonicalUploadMIME(items[i].Ext); ok {
				items[i].MimeType = m
			}
		}
	}
	return items, nil
}

// DeleteAttachment 校验归属与引用计数后删除物理文件及数据库记录。
// 若仍被其他笔记引用且 force=false，返回 (refCount, ErrAttachmentReferenced)。
func (u *UploadService) DeleteAttachment(userID int64, filename string, excludeNoteID *int64, force bool) (int, error) {
	if filename == "" || filename != filepath.Base(filename) || strings.ContainsAny(filename, `/\`) || filename == "." || filename == ".." {
		return 0, ErrAttachmentNotFound
	}
	rec, err := model.GetUploadRecord(filename)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrAttachmentNotFound
		}
		return 0, err
	}
	if rec.UserID != userID {
		return 0, ErrAttachmentNotFound
	}
	refCount, err := model.CountUploadRefs(filename, excludeNoteID)
	if err != nil {
		return 0, err
	}
	if refCount > 0 && !force {
		return refCount, ErrAttachmentReferenced
	}
	if u.Dir != "" {
		target := filepath.Join(u.Dir, filename)
		if info, lerr := os.Lstat(target); lerr == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return 0, ErrAttachmentNotFound
			}
			if rerr := os.Remove(target); rerr != nil && !os.IsNotExist(rerr) {
				return 0, rerr
			}
		} else if !os.IsNotExist(lerr) {
			return 0, lerr
		}
	}
	if err := model.DeleteUploadRecord(filename, userID); err != nil {
		return 0, err
	}
	return 0, nil
}
