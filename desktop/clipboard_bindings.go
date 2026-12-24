package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"stickynote/app"
)

const maxClipboardFiles = 20

// ClipboardPayload 桌面原生剪贴板读取结果（图片/动图文件、通用附件、位图或文本）。
type ClipboardPayload struct {
	Kind         string          `json:"kind"` // "images" | "attachments" | "mixed" | "text" | "empty"
	URLs         []string        `json:"urls,omitempty"`
	Attachments  []*UploadResult `json:"attachments,omitempty"`
	Text         string          `json:"text,omitempty"`
	SkippedFiles int             `json:"skipped_files,omitempty"`
}

// nativeClipboardData 底层平台剪贴板探测结果（供单测注入替身，避免污染宿主机真实剪贴板）。
type nativeClipboardData struct {
	FilePaths []string
	ImageName string
	ImageData []byte
}

// clipboardGetText / clipboardGetNative 可注入：生产走 Wails/Windows 原生 API，测试可替身。
var (
	clipboardGetText   = wailsRuntime.ClipboardGetText
	clipboardGetNative = readNativeClipboard
)

// ReadClipboardText v2.7.4：供 Windows 桌面端编辑器自绘右键菜单「粘贴为纯文本」调用，
// 绕开 WebView2 中 navigator.clipboard.readText() 受安全上下文/权限限制的问题。
func (l *LocalService) ReadClipboardText() (string, error) {
	if l.ctx == nil {
		return "", errors.New("DESKTOP_RUNTIME_NOT_READY")
	}
	return clipboardGetText(l.ctx)
}

// ReadClipboardPayload 供桌面端编辑器「粘贴」与文件管理器复制图片/附件粘贴调用。
// 优先检测系统剪贴板中的文件列表（CF_HDROP，如资源管理器复制图片或受控非图片附件）或原始动图/位图；
// 读取本地文件前强制 os.Lstat 拒绝符号链接/目录、严格按白名单拦截 .svg/可执行文件并校验动态大小上限，
// 再统一走 UploadBytes。
func (l *LocalService) ReadClipboardPayload() (*ClipboardPayload, error) {
	if l.ctx == nil {
		return nil, errors.New("DESKTOP_RUNTIME_NOT_READY")
	}
	maxMB := l.desktopUploadMaxMB()
	maxBytes := int64(maxMB) * 1024 * 1024

	native, _ := clipboardGetNative(maxBytes)
	if native != nil {
		if len(native.FilePaths) > 0 && l.uploader != nil {
			urls := make([]string, 0, len(native.FilePaths))
			attachments := make([]*UploadResult, 0)
			skipped := 0
			limit := len(native.FilePaths)
			if limit > maxClipboardFiles {
				skipped += limit - maxClipboardFiles
				limit = maxClipboardFiles
			}
			for _, p := range native.FilePaths[:limit] {
				ext := strings.ToLower(filepath.Ext(p))
				if !app.IsAllowedUploadExt(ext) {
					skipped++
					continue
				}
				info, serr := os.Lstat(p)
				if serr != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Size() <= 0 || info.Size() > maxBytes {
					skipped++
					continue
				}
				raw, rerr := os.ReadFile(p)
				if rerr != nil {
					skipped++
					continue
				}
				up, uerr := l.UploadBytes(filepath.Base(p), raw)
				if uerr != nil {
					skipped++
					continue
				}
				if up.IsAttachment {
					attachments = append(attachments, up)
				} else {
					urls = append(urls, up.URL)
				}
			}
			switch {
			case len(urls) > 0 && len(attachments) > 0:
				return &ClipboardPayload{Kind: "mixed", URLs: urls, Attachments: attachments, SkippedFiles: skipped}, nil
			case len(urls) > 0:
				return &ClipboardPayload{Kind: "images", URLs: urls, SkippedFiles: skipped}, nil
			case len(attachments) > 0:
				return &ClipboardPayload{Kind: "attachments", Attachments: attachments, SkippedFiles: skipped}, nil
			case skipped > 0:
				return &ClipboardPayload{Kind: "empty", SkippedFiles: skipped}, nil
			}
		}
		if len(native.ImageData) > 0 && native.ImageName != "" && l.uploader != nil {
			up, uerr := l.UploadBytes(native.ImageName, native.ImageData)
			if uerr == nil {
				return &ClipboardPayload{Kind: "images", URLs: []string{up.URL}}, nil
			}
		}
	}

	text, err := clipboardGetText(l.ctx)
	if err != nil {
		return nil, err
	}
	if text == "" {
		return &ClipboardPayload{Kind: "empty"}, nil
	}
	return &ClipboardPayload{Kind: "text", Text: text}, nil
}
