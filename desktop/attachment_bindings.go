package main

// attachment_bindings.go —— 2.7.8-2 桌面端通用非图片附件：动态上限、原生多选上传、
// 本地附件管理绑定（List/Delete/UploadAttachmentBytes）与 Wails AssetServer 安全预览/下载中间件。

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"stickynote-desktop/synclocal"
	"stickynote/app"
	"stickynote/database"
	"stickynote/model"
)

const (
	desktopAttachmentFilterPattern = "*.pdf;*.doc;*.docx;*.xls;*.xlsx;*.ppt;*.pptx;*.txt;*.md;*.csv;*.json;*.xml;*.yaml;*.yml;*.log;*.zip;*.7z;*.rar;*.mp3;*.wav;*.m4a;*.mp4;*.mov;*.webm"
	desktopAttachmentSandboxCSP    = "sandbox; default-src 'none'; object-src 'none'"
)

// desktopUploadMaxMB 读取本地 configs.max_attachment_mb（1~512MB，默认 30MB）；
// 若测试显式设置 uploader.MaxFileMB > 0 则优先遵循测试覆盖。
func (l *LocalService) desktopUploadMaxMB() int {
	if l != nil && l.uploader != nil && l.uploader.MaxFileMB > 0 {
		return l.uploader.MaxFileMB
	}
	mb := model.GetUploadMaxMB()
	if mb <= 0 {
		return model.DefaultUploadMaxMB
	}
	return mb
}

func toDesktopUploadResult(r *app.UploadResult) *UploadResult {
	if r == nil {
		return nil
	}
	return &UploadResult{
		Filename:     r.Filename,
		URL:          r.URL,
		OriginalName: r.OriginalName,
		Size:         r.Size,
		MimeType:     r.MimeType,
		Ext:          r.Ext,
		IsAttachment: r.IsAttachment,
	}
}

func journalLocalUpload(res *app.UploadResult) {
	if res == nil || database.DB == nil {
		return
	}
	if jerr := synclocal.MarkAttachmentLocal(database.DB, res.Filename, res.SHA256, res.Size); jerr != nil {
		log.Printf("[sync] attachment journal mark failed %s: %v", res.Filename, jerr)
	}
}

// UploadAttachmentBytes 校验并保存非图片通用附件，返回完整附件元数据并登记同步上传账本。
func (l *LocalService) UploadAttachmentBytes(originalName string, data []byte) (*UploadResult, error) {
	if l.uploader == nil {
		return nil, errors.New("DESKTOP_UPLOADER_NOT_READY")
	}
	res, err := l.uploader.SaveAttachmentBytes(l.userID, originalName, data)
	if err != nil {
		return nil, err
	}
	journalLocalUpload(res)
	return toDesktopUploadResult(res), nil
}

// PickAndUploadAttachments 2.7.8-2：桌面端原生多选文件对话框上传通用非图片附件。
// 绕开 WebView2 <input type="file"> 模态框关闭闪退；单文件失败隔离记录在 failed 中，不中断其余文件。
func (l *LocalService) PickAndUploadAttachments() (map[string]any, error) {
	if l.ctx == nil {
		return nil, errors.New("DESKTOP_RUNTIME_NOT_READY")
	}
	if l.uploader == nil {
		return nil, errors.New("DESKTOP_UPLOADER_NOT_READY")
	}
	paths, err := openMultipleFilesDialog(l.ctx, wailsRuntime.OpenDialogOptions{
		Title: "选择要插入的附件",
		Filters: []wailsRuntime.FileFilter{
			{
				DisplayName: "支持的附件文件 (PDF/Office/文本/压缩包/音视频)",
				Pattern:     desktopAttachmentFilterPattern,
			},
		},
	})
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return map[string]any{"cancelled": true}, nil
	}

	maxMB := l.desktopUploadMaxMB()
	maxBytes := int64(maxMB) * 1024 * 1024
	uploaded := make([]*UploadResult, 0, len(paths))
	failed := make([]map[string]any, 0)

	recordFail := func(filename, reason string) {
		failed = append(failed, map[string]any{
			"filename": filename,
			"error":    reason,
		})
	}

	for _, inPath := range paths {
		if inPath == "" {
			continue
		}
		baseName := filepath.Base(inPath)
		ext := strings.ToLower(filepath.Ext(baseName))
		if !app.IsAllowedAttachmentExt(ext) {
			recordFail(baseName, "不支持的附件格式")
			continue
		}
		info, serr := os.Lstat(inPath)
		if serr != nil {
			recordFail(baseName, fmt.Sprintf("无法读取所选附件：%v", serr))
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			recordFail(baseName, "不支持上传符号链接文件")
			continue
		}
		if info.IsDir() || info.Size() <= 0 {
			recordFail(baseName, "请选择有效的非空附件文件")
			continue
		}
		if info.Size() > maxBytes {
			recordFail(baseName, fmt.Sprintf("文件超过大小限制（%dMB）", maxMB))
			continue
		}
		data, rerr := os.ReadFile(inPath)
		if rerr != nil {
			recordFail(baseName, fmt.Sprintf("读取附件失败：%v", rerr))
			continue
		}
		res, uerr := l.UploadAttachmentBytes(baseName, data)
		if uerr != nil {
			recordFail(baseName, uerr.Error())
			continue
		}
		uploaded = append(uploaded, res)
	}

	return map[string]any{
		"cancelled": false,
		"uploaded":  uploaded,
		"failed":    failed,
	}, nil
}

// ListAttachments 与 GET /api/attachments?note_id=ID 同构：返回当前用户或指定笔记引用的附件列表。
func (l *LocalService) ListAttachments(noteID *int64) (map[string]any, error) {
	if l.uploader == nil {
		return nil, errors.New("DESKTOP_UPLOADER_NOT_READY")
	}
	return dbReadGuard(func() (map[string]any, error) {
		if noteID != nil && *noteID > 0 {
			locked, err := model.FolderLockedForNote(*noteID, l.userID, l.folderGrantSet())
			if err != nil {
				return nil, err
			}
			if locked {
				return nil, model.ErrFolderLocked
			}
		}
		items, err := l.uploader.ListAttachments(l.userID, noteID)
		if err != nil {
			return nil, err
		}
		if items == nil {
			items = []model.AttachmentItem{}
		}
		for i := range items {
			if !items[i].IsAttachment && app.IsAllowedAttachmentExt(items[i].Ext) {
				items[i].IsAttachment = true
			}
		}
		return map[string]any{"attachments": items}, nil
	})
}

// DeleteAttachment 与 DELETE /api/attachments/:filename?exclude_note_id=&force= 同构。
// 因 Wails 错误仅携带字符串，若附件仍被其他笔记引用且未强制删除，返回
// {deleted:false, conflict:true, ref_count:N, error:...} 供 LocalTransport 还原 HTTP 409。
func (l *LocalService) DeleteAttachment(filename string, excludeNoteID *int64, force bool) (map[string]any, error) {
	if l.uploader == nil {
		return nil, errors.New("DESKTOP_UPLOADER_NOT_READY")
	}
	refCount, err := l.uploader.DeleteAttachment(l.userID, filename, excludeNoteID, force)
	if err != nil {
		if errors.Is(err, app.ErrAttachmentReferenced) {
			return map[string]any{
				"deleted":   false,
				"conflict":  true,
				"ref_count": refCount,
				"error":     "该附件仍被其他笔记引用，确认后可强制删除",
			}, nil
		}
		return nil, err
	}
	if database.DB != nil {
		_ = synclocal.DeleteAttachmentJournal(database.DB, filepath.Base(filename))
	}
	return map[string]any{
		"deleted":  true,
		"message":  "删除成功",
		"filename": filepath.Base(filename),
	}, nil
}

// desktopUploadAssetMiddleware 拦截 Wails AssetServer 的 /uploads/:name 请求（进程内零监听），
// 使桌面端本地附件与服务端 ServeUpload 保持同构的 ?download=1 / ?preview=1 / Range(206) / CSP 沙箱语义。
func desktopUploadAssetMiddleware(uploadDir string) assetserver.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if (r.Method != http.MethodGet && r.Method != http.MethodHead) || !strings.HasPrefix(r.URL.Path, "/uploads/") {
				next.ServeHTTP(w, r)
				return
			}
			name := strings.TrimPrefix(r.URL.Path, "/uploads/")
			if name == "" || name == "." || name == ".." || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) {
				http.NotFound(w, r)
				return
			}
			target := filepath.Join(uploadDir, name)
			info, err := os.Lstat(target)
			if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				http.NotFound(w, r)
				return
			}
			realPath, err := filepath.EvalSymlinks(target)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			realPath, err = filepath.Abs(realPath)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			uploadReal, err := filepath.EvalSymlinks(uploadDir)
			if err != nil {
				uploadReal = uploadDir
			}
			uploadAbs, err := filepath.Abs(uploadReal)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			rel, err := filepath.Rel(uploadAbs, realPath)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
				http.NotFound(w, r)
				return
			}

			f, err := os.Open(target)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			defer f.Close()

			var rec *model.UploadMeta
			if database.GetDB() != nil {
				rec, _ = model.GetUploadRecord(name)
			}

			ext := strings.ToLower(filepath.Ext(name))
			canonicalMIME, isAttByExt, knownExt := app.CanonicalUploadMIME(ext)
			isAttachment := isAttByExt || (rec != nil && rec.IsAttachment) || !knownExt

			w.Header().Set("X-Content-Type-Options", "nosniff")
			if !isAttachment {
				if canonicalMIME != "" {
					w.Header().Set("Content-Type", canonicalMIME)
				}
				http.ServeContent(w, r, name, info.ModTime(), f)
				return
			}

			downloadName := name
			if rec != nil && strings.TrimSpace(rec.OriginalName) != "" {
				downloadName = app.SanitizeOriginalFilename(rec.OriginalName, name)
			}
			q := r.URL.Query()
			preview := q.Get("preview") == "1" || strings.EqualFold(q.Get("preview"), "true")
			download := q.Get("download") == "1" || strings.EqualFold(q.Get("download"), "true")

			w.Header().Set("Cache-Control", "private, max-age=3600")
			if !preview || download {
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Content-Disposition", desktopContentDisposition("attachment", downloadName))
				http.ServeContent(w, r, downloadName, info.ModTime(), f)
				return
			}

			if canonicalMIME == "" {
				canonicalMIME = "application/octet-stream"
			}
			if app.IsSandboxPreviewExt(ext) {
				w.Header().Set("Content-Security-Policy", desktopAttachmentSandboxCSP)
				w.Header().Set("Content-Type", canonicalMIME)
				w.Header().Set("Content-Disposition", desktopContentDisposition("inline", downloadName))
				http.ServeContent(w, r, downloadName, info.ModTime(), f)
				return
			}
			if app.IsMediaAttachmentExt(ext) {
				w.Header().Set("Content-Type", canonicalMIME)
				w.Header().Set("Accept-Ranges", "bytes")
				w.Header().Set("Content-Disposition", desktopContentDisposition("inline", downloadName))
				http.ServeContent(w, r, downloadName, info.ModTime(), f)
				return
			}
			w.Header().Set("Content-Security-Policy", desktopAttachmentSandboxCSP)
			w.Header().Set("Content-Type", canonicalMIME)
			w.Header().Set("Content-Disposition", desktopContentDisposition("attachment", downloadName))
			http.ServeContent(w, r, downloadName, info.ModTime(), f)
		})
	}
}

func desktopContentDisposition(disposition, filename string) string {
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
