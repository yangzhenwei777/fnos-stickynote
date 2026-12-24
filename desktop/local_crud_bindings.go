package main

// local_crud_bindings.go —— LocalService 笔记/文件夹/附件基础 CRUD 绑定（TD-009 拆分，零行为变化）。

import (
	"errors"
	"log"
	"stickynote-desktop/synclocal"
	"stickynote/database"
	"stickynote/model"
)

// ---- 笔记 ----

func (l *LocalService) CreateNote(title, content, tags string, folderID *int64) (*model.Note, error) {
	if err := l.ensureFolderUnlocked(folderID); err != nil {
		return nil, err
	}
	n, err := l.notes.CreateNote(l.userID, title, content, tags, folderID)
	if err == nil {
		wakeScheduler() // 业务与 Outbox 已在同一事务提交
	}
	return n, err
}

func (l *LocalService) UpdateNote(id int64, title, content, tags string, baseVersion int64) (*model.Note, error) {
	n, err := l.notes.UpdateNote(id, l.userID, title, content, tags, baseVersion)
	if err == nil {
		wakeScheduler() // 业务与 Outbox 已在同一事务提交
	}
	return n, err
}

func (l *LocalService) GetNote(id int64) (*model.Note, error) {
	// P1-1：只读绑定统一超时护栏（详见 db_guard.go 顶部取舍说明）
	return dbReadGuard(func() (*model.Note, error) {
		locked, err := model.FolderLockedForNote(id, l.userID, l.folderGrantSet())
		if err != nil {
			return nil, err
		}
		if locked {
			return nil, model.ErrFolderLocked
		}
		return l.notes.GetNote(id, l.userID)
	})
}

func (l *LocalService) ListNotes(page, pageSize int, q, tag, sortBy string, folderID *int64) (*model.NoteListResponse, error) {
	return dbReadGuard(func() (*model.NoteListResponse, error) {
		return l.notes.ListNotes(l.userID, page, pageSize, q, tag, sortBy, folderID, l.folderGrantSet())
	})
}

func (l *LocalService) DeleteNote(id int64) error {
	if err := l.notes.DeleteNote(id, l.userID); err != nil {
		return err
	}
	wakeScheduler() // v21.147 实时同步：变更入队后立刻触发同步
	return nil
}

func (l *LocalService) MoveNote(id int64, folderID *int64) (int64, error) {
	if err := l.ensureFolderUnlocked(folderID); err != nil {
		return 0, err
	}
	// 桌面本地路径：返回版本即当前本地版本（本地移动不动 version，v21.87 语义保持）
	// 返回值供 LocalTransport 复刻 handler 的 {message, version} 响应（开发纪律 A-15）。
	version, err := l.notes.MoveNoteToFolder(id, l.userID, folderID)
	if err != nil {
		return 0, err
	}
	wakeScheduler() // v21.147 实时同步：变更入队后立刻触发同步
	return version, nil
}

// PinNote v2.7.1 笔记置顶/取消置顶（与 PUT /api/notes/:id/pin 同构）。
func (l *LocalService) PinNote(id int64, pinned bool) (map[string]any, error) {
	locked, err := model.FolderLockedForNote(id, l.userID, l.folderGrantSet())
	if err != nil {
		return nil, err
	}
	if locked {
		return nil, model.ErrFolderLocked
	}
	isPinned, pinnedAt, ver, err := l.notes.SetNotePinned(id, l.userID, pinned)
	if err != nil {
		return nil, err
	}
	wakeScheduler()
	resp := map[string]any{
		"message":   "更新成功",
		"is_pinned": isPinned,
		"version":   ver,
	}
	if pinnedAt != nil {
		resp["pinned_at"] = pinnedAt
	}
	return resp, nil
}

// ---- 加密（与 handler/note_encrypt.go 同语义，SOURCE-FACT §3 纪律逐条内嵌） ----

func (l *LocalService) EncryptNote(id int64, password, confirmPassword string) error {
	// 桌面本地路径：返回版本即当前本地版本（本地加密不 bump，§25 P0-1 语义保持）
	if _, err := l.notes.EncryptNote(id, l.userID, password, confirmPassword); err != nil {
		return err
	}
	wakeScheduler() // v21.147 实时同步：变更入队后立刻触发同步
	return nil
}

func (l *LocalService) DecryptNote(id int64, password string) (string, error) {
	p, err := l.notes.DecryptNote(id, l.userID, password)
	if err == nil {
		wakeScheduler() // 业务与 Outbox 已在同一事务提交
	}
	return p, err
}

func (l *LocalService) VerifyEncrypt(id int64, password string) (*model.Note, error) {
	return dbReadGuard(func() (*model.Note, error) { return l.notes.VerifyEncrypt(id, l.userID, password) })
}

func (l *LocalService) UpdateEncrypted(id int64, title, tags, plaintext, password string, baseVersion int64) (*model.Note, error) {
	n, err := l.notes.UpdateEncrypted(id, l.userID, title, tags, plaintext, password, baseVersion)
	if err == nil {
		wakeScheduler() // 业务与 Outbox 已在同一事务提交
	}
	return n, err
}

// ---- 文件夹 ----

func (l *LocalService) ListFolders() ([]model.Folder, error) {
	return dbReadGuard(func() ([]model.Folder, error) {
		return l.folders.List(l.userID, l.folderGrantSet())
	})
}

// 文件夹 binding 的 Outbox 入队（P1 批次2，§25 Dirty 规则；未登录零副作用同 enqueueNote）。
func (l *LocalService) enqueueFolder(folderID int64, operation string) {
	if workerPtr() == nil {
		return
	}
	if err := synclocal.EnqueueFolderOp(database.DB, folderID, operation); err != nil {
		log.Printf("[sync] enqueue %s folder %d failed: %v", operation, folderID, err)
	}
}

func (l *LocalService) CreateFolder(name string) (*model.Folder, error) {
	return l.CreateFolderInParent(name, nil)
}

func (l *LocalService) CreateFolderInParent(name string, parentID *int64) (*model.Folder, error) {
	if parentID != nil && *parentID > 0 {
		if err := l.ensureFolderUnlocked(parentID); err != nil {
			return nil, err
		}
	}
	f, err := l.folders.CreateInParent(l.userID, name, parentID)
	if err == nil && f != nil && f.ID != nil {
		wakeScheduler()
	}
	return f, err
}

func (l *LocalService) RenameFolder(id int64, name string) error {
	if err := l.folders.Rename(id, l.userID, name); err != nil {
		return err
	}
	wakeScheduler()
	return nil
}

func (l *LocalService) MoveFolder(id int64, position string) error {
	if err := l.folders.Move(id, l.userID, position); err != nil {
		return err
	}
	// 重排与集合级 Outbox 已在同一事务提交。
	wakeScheduler()
	return nil
}

func (l *LocalService) DeleteFolder(id int64) error {
	if err := l.ensureFolderUnlocked(&id); err != nil {
		return err
	}
	// 文件夹及受影响笔记的 Outbox 均由 App Facade 在同一事务内处理。
	if err := l.folders.Delete(id, l.userID); err != nil {
		return err
	}
	l.forgetFolderUnlock(id)
	wakeScheduler()
	return nil
}

// ---- 附件（bytes 进，/uploads 出；预览/下载经 AssetServer 中间件直读） ----

func (l *LocalService) UploadBytes(originalName string, data []byte) (*UploadResult, error) {
	if l.uploader == nil {
		return nil, errors.New("DESKTOP_UPLOADER_NOT_READY")
	}
	res, err := l.uploader.SaveUploadBytes(l.userID, originalName, data)
	if err != nil {
		return nil, err
	}
	// P1 批次3：登记上传账本（push 预传据此免传/重传）。
	journalLocalUpload(res)
	return toDesktopUploadResult(res), nil
}

// AppInfo 就绪探测与运行参数回传。
func (l *LocalService) AppInfo() map[string]any {
	return map[string]any{"desktop": true, "phase": "P0-A-wiring"}
}
