package main

// import_bindings.go —— 桌面离线「导入笔记」（.md/.txt/.html/.htm）。
//
// 背景（缺陷修复）：Web 端经 `POST /api/notes/import` 导入，但桌面 LocalTransport 的
// 路由表里**从未接线**该端点，且未接线路由当时返回的是「成功形状的 501」，
// 于是前端把错误对象当笔记插入列表并弹「导入成功」——用户看到一条空笔记、随后消失。
//
// 本文件补齐 Go 侧能力，与在线导入**共用同一套转换与消毒实现**（`stickynote/notetext`），
// 保证在线/离线产出逐字节一致：
//
//	multipart 解析 / 大小闸门  →  handler.ImportFile（在线）
//	Wails Binding 字节入参     →  本文件（离线）
//	标题提取·消毒·md/txt/html 转换·GFM 任务清单·内容白名单消毒  →  notetext（两端共用）
//	配额·落库·事件             →  各自宿主（在线走 app.NewServerNoteService；离线走本地 NoteService）
//
// 桌面落库语义（与 §25 一致）：本地 NoteService 属桌面模式——**零 ChangeLog、零 version++**；
// CreateNote 内部已按 §25 入 Outbox，未登录时零副作用（离线单机行为不变）。

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"stickynote-desktop/synclocal"
	"stickynote/app"
	"stickynote/database"
	"stickynote/model"
	"stickynote/notetext"
)

// openFileDialog / openMultipleFilesDialog 可注入：生产 = Wails 原生打开文件对话框；测试可替身，避免阻塞。
var (
	openFileDialog          = wailsRuntime.OpenFileDialog
	openMultipleFilesDialog = wailsRuntime.OpenMultipleFilesDialog
)

// ErrImportEmpty 导入内容为空（0 字节文件）。
var ErrImportEmpty = errors.New("导入文件为空")

// desktopImportSizeLimit 桌面侧导入硬上限：与在线同一配置键与同一换算规则
// （notetext.SizeLimitForConfig），避免"同一份文件在线能导、离线报错"。
func desktopImportSizeLimit() int64 {
	kb := 0
	if v, err := model.GetConfig("max_note_content_kb"); err == nil {
		if n, ok := atoiAllow0(v); ok {
			kb = n
		}
	}
	return notetext.SizeLimitForConfig(kb)
}

// ImportNote 把文件字节导入为一条本地笔记，返回新建的笔记（形状与 Web 端
// `POST /api/notes/import` 的 201 响应一致，前端可无差别渲染）。
//
// filename 仅用于①扩展名白名单校验 ②无 Markdown 标题时回退为文件名。
// 错误串面向用户，可直接上屏（经 LocalTransport 的 ERROR_RULES 映射为 400/403 等状态码）。
//
// ⭐ v21.213（211b 实机·导入笔记落到「我的笔记」而非当前文件夹）：补folderID 透传。
// 定罪：原实现末尾硬编码 `l.CreateNote(title, content, "", nil)` —— **folderID 写死 nil**，
// 而 `CreateNote` 本身就支持 `folderID *int64`（main.go:156）。前端 LocalTransport 的
// `POST /notes` 也确实传了 `i(a.folder_id)`，**只有导入路径把它丢了**。
// 后果：无论用户在哪个文件夹点导入，笔记一律落到「我的笔记」（folder_id=NULL）。
// 修法：签名加 folderID 并透传；nil 仍表示"我的笔记"，与 CreateNote 语义一致。
// 旧调用点（测试/无文件夹导入）传 nil 即可，**零破坏**。
func (l *LocalService) rollbackDesktopUploads(filenames []string) {
	for _, name := range filenames {
		safe := filepath.Base(name)
		if safe == "" || safe == "." || safe == ".." {
			continue
		}
		if l.uploader != nil && l.uploader.Dir != "" {
			_ = os.Remove(filepath.Join(l.uploader.Dir, safe))
		}
		_ = model.DeleteUploadByFilename(safe, l.userID)
		if database.DB != nil {
			_ = synclocal.DeleteAttachmentJournal(database.DB, safe)
		}
	}
}

func (l *LocalService) importNoteWithStats(filename string, data []byte, folderID *int64) (*model.Note, int, int, error) {
	if err := l.ensureFolderUnlocked(folderID); err != nil {
		return nil, 0, 0, err
	}
	if len(data) == 0 {
		return nil, 0, 0, ErrImportEmpty
	}
	if !notetext.AllowedExt(notetext.ExtOf(filename)) {
		return nil, 0, 0, errors.New("仅支持 .md / .txt / .html / .htm 文件")
	}
	limit := desktopImportSizeLimit()
	if int64(len(data)) > limit {
		return nil, 0, 0, fmt.Errorf("导入文件过大，上限 %dMB", limit/(1<<20))
	}

	// 转换 + 内嵌 Base64 静/动图提取落盘（复用 UploadBytes 同步写 uploads 表与本地上传账本）+ 白名单消毒
	var saver notetext.EmbeddedImageSaver
	if l.uploader != nil {
		saver = func(ext string, imgBytes []byte) (string, string, error) {
			res, serr := l.UploadBytes("embedded"+ext, imgBytes)
			if serr != nil {
				return "", "", serr
			}
			return res.URL, res.Filename, nil
		}
	}
	conv, err := notetext.ConvertWithImages(filename, data, saver)
	if err != nil {
		return nil, 0, 0, err
	}

	// 解包后校验最终正文大小（与服务端 ImportFile 对齐，防大 Base64 图触发正文上限误杀）
	if v, cerr := model.GetConfig("max_note_content_kb"); cerr == nil {
		if maxKB, ok := atoiAllow0(v); ok && maxKB > 0 && len(conv.HTML) > maxKB*1024 {
			l.rollbackDesktopUploads(conv.SavedFiles)
			return nil, 0, 0, fmt.Errorf("正文内容过大，限制 %dKB（与单篇笔记上限一致）", maxKB)
		}
	}

	// 配额（与 GetQuota / 在线导入同口径：max_notes_per_user，0 = 不限）
	limitNotes := 1000
	if v, err := model.GetConfig("max_notes_per_user"); err == nil {
		if n, ok := atoiAllow0(v); ok {
			limitNotes = n
		}
	}
	if limitNotes > 0 {
		cnt, cerr := model.CountActiveNotes(l.userID)
		if cerr == nil && cnt >= limitNotes {
			l.rollbackDesktopUploads(conv.SavedFiles)
			return nil, 0, 0, fmt.Errorf("已达到笔记数量上限（%d 篇），请先清理不需要的笔记", limitNotes)
		}
	}

	// 落库：复用既有绑定（内置 §25 Outbox 入队；未登录零副作用）
	// ⭐ v21.213：透传 folderID（导入应落在「用户当前所在文件夹」，见函数头定罪）。
	note, err := l.CreateNote(conv.Title, conv.HTML, "", folderID)
	if err != nil {
		l.rollbackDesktopUploads(conv.SavedFiles)
		return nil, 0, 0, err
	}
	return note, conv.SavedImages, conv.SkippedImages, nil
}

func (l *LocalService) ImportNote(filename string, data []byte, folderID *int64) (*model.Note, error) {
	note, _, _, err := l.importNoteWithStats(filename, data, folderID)
	return note, err
}

// PickAndImportNote 2.7.3-2：桌面端原生文件选择对话框导入笔记（.md/.txt/.html/.htm）。
//
// 根因定罪（2026-12-17 诊断包 app-2026-12-17.log 实锤 5 次崩溃）：
// WebView2 Evergreen 159.x 下网页 <input type="file"> 关闭模态框（无论确认/取消/ESC）
// 会同步向 Wails 主窗口发送 WM_SETFOCUS → Frontend.onFocus → go-webview2 Chromium.Focus()
// → ICoreWebView2Controller::MoveFocus 返回瞬态 COM 错误 → errorCallback 硬调 os.Exit(1) 强杀进程。
// 改走 Go 侧 Wails 原生 OpenFileDialog（与 PortableImport 同架构）彻底绕开 WebView2 文件框重入，
// 且省去大文件经 IPC 传输的额外内存开销。
func (l *LocalService) PickAndImportNote(folderID *int64) (map[string]any, error) {
	if l.ctx == nil {
		return nil, errors.New("DESKTOP_RUNTIME_NOT_READY")
	}
	if err := l.ensureFolderUnlocked(folderID); err != nil {
		return nil, err
	}
	inPath, err := openFileDialog(l.ctx, wailsRuntime.OpenDialogOptions{
		Title: "导入笔记",
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "笔记文件 (*.md;*.txt;*.html;*.htm)", Pattern: "*.md;*.txt;*.html;*.htm"},
		},
	})
	if err != nil {
		return nil, err
	}
	if inPath == "" {
		return map[string]any{"cancelled": true}, nil
	}
	info, err := os.Stat(inPath)
	if err != nil {
		return nil, fmt.Errorf("无法读取所选文件：%w", err)
	}
	if info.IsDir() {
		return nil, errors.New("请选择单个笔记文件")
	}
	if info.Size() == 0 {
		return nil, ErrImportEmpty
	}
	limit := desktopImportSizeLimit()
	if info.Size() > limit {
		return nil, fmt.Errorf("导入文件过大，上限 %dMB", limit/(1<<20))
	}
	data, err := os.ReadFile(inPath)
	if err != nil {
		return nil, fmt.Errorf("读取导入文件失败：%w", err)
	}
	note, importedImgs, skippedImgs, err := l.importNoteWithStats(filepath.Base(inPath), data, folderID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"cancelled":       false,
		"note":            note,
		"imported_images": importedImgs,
		"skipped_images":  skippedImgs,
	}, nil
}

// PickAndImportNotes 2.7.8-2：桌面端原生多选文件对话框批量导入笔记（.md/.txt/.html/.htm）。
// 绕开 WebView2 <input type="file" multiple> 模态框关闭时的 MoveFocus 闪退，单文件失败隔离不中断其余文件。
func (l *LocalService) PickAndImportNotes(folderID *int64) (map[string]any, error) {
	if l.ctx == nil {
		return nil, errors.New("DESKTOP_RUNTIME_NOT_READY")
	}
	if err := l.ensureFolderUnlocked(folderID); err != nil {
		return nil, err
	}
	paths, err := openMultipleFilesDialog(l.ctx, wailsRuntime.OpenDialogOptions{
		Title: "导入笔记",
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "笔记文件 (*.md;*.txt;*.html;*.htm)", Pattern: "*.md;*.txt;*.html;*.htm"},
		},
	})
	if err != nil {
		return nil, err
	}
	if len(paths) == 0 {
		return map[string]any{"cancelled": true}, nil
	}

	limit := desktopImportSizeLimit()
	importedNotes := make([]*model.Note, 0, len(paths))
	failedList := make([]map[string]any, 0)
	totalImportedImgs := 0
	totalSkipped := 0

	recordFail := func(filename, reason string) {
		failedList = append(failedList, map[string]any{
			"filename": filename,
			"error":    reason,
		})
	}

	for _, inPath := range paths {
		if inPath == "" {
			continue
		}
		baseName := filepath.Base(inPath)
		info, serr := os.Lstat(inPath)
		if serr != nil {
			recordFail(baseName, fmt.Sprintf("无法读取所选文件：%v", serr))
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			recordFail(baseName, "不支持导入符号链接文件")
			continue
		}
		if info.IsDir() {
			recordFail(baseName, "请选择单个笔记文件")
			continue
		}
		if !notetext.AllowedExt(notetext.ExtOf(baseName)) {
			recordFail(baseName, "仅支持 .md / .txt / .html / .htm 文件")
			continue
		}
		if info.Size() == 0 {
			recordFail(baseName, ErrImportEmpty.Error())
			continue
		}
		if info.Size() > limit {
			recordFail(baseName, fmt.Sprintf("导入文件过大，上限 %dMB", limit/(1<<20)))
			continue
		}
		data, rerr := os.ReadFile(inPath)
		if rerr != nil {
			recordFail(baseName, fmt.Sprintf("读取导入文件失败：%v", rerr))
			continue
		}
		note, importedImgs, skippedImgs, ierr := l.importNoteWithStats(baseName, data, folderID)
		if ierr != nil {
			recordFail(baseName, ierr.Error())
			continue
		}
		importedNotes = append(importedNotes, note)
		totalImportedImgs += importedImgs
		totalSkipped += skippedImgs
	}

	return map[string]any{
		"cancelled":       false,
		"imported":        importedNotes,
		"failed":          failedList,
		"imported_images": totalImportedImgs,
		"skipped_images":  totalSkipped,
	}, nil
}

// PickAndUploadImage 2.7.3-2：桌面端编辑器原生文件选择对话框插入图片。
// 同步消除 EditorToolbar <input type="file"> 在 WebView2 159.x 下的同类闪退隐患。
func (l *LocalService) PickAndUploadImage() (map[string]any, error) {
	if l.ctx == nil {
		return nil, errors.New("DESKTOP_RUNTIME_NOT_READY")
	}
	inPath, err := openFileDialog(l.ctx, wailsRuntime.OpenDialogOptions{
		Title: "选择要插入的图片",
		Filters: []wailsRuntime.FileFilter{
			{DisplayName: "图片文件 (*.png;*.jpg;*.jpeg;*.gif;*.webp;*.apng)", Pattern: "*.png;*.jpg;*.jpeg;*.gif;*.webp;*.apng"},
		},
	})
	if err != nil {
		return nil, err
	}
	if inPath == "" {
		return map[string]any{"cancelled": true}, nil
	}
	info, err := os.Lstat(inPath)
	if err != nil {
		return nil, fmt.Errorf("无法读取所选图片：%w", err)
	}
	if info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Size() == 0 {
		return nil, errors.New("请选择有效的图片文件")
	}
	ext := strings.ToLower(filepath.Ext(inPath))
	if !app.IsAllowedImageExt(ext) {
		return nil, app.ErrFileTypeRejected
	}
	maxMB := l.desktopUploadMaxMB()
	if info.Size() > int64(maxMB)*1024*1024 {
		return nil, fmt.Errorf("图片文件过大，上限 %dMB", maxMB)
	}
	data, err := os.ReadFile(inPath)
	if err != nil {
		return nil, fmt.Errorf("读取图片失败：%w", err)
	}
	res, err := l.UploadBytes(filepath.Base(inPath), data)
	if err != nil {
		return nil, err
	}
	return map[string]any{"cancelled": false, "url": res.URL, "filename": res.Filename}, nil
}
