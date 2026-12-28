package main

// local_extras.go — P0-A 收官切片的补充绑定：真实 Vue 前端启动链路所需的最小端点集。
// 响应形状逐项对齐服务端 handler（LocalTransport adapter 只做同构转发，不做二次翻译），
// 未接线域（export blob / backup / admin / configs 管理 / TOTP）由 adapter 统一 501 明示，
// 不静默吞掉。LocalLogin 是开发档会话桩；正式离线解锁（DPAPI 设备令牌）按 v20 §99~101 属 P3。

import (
	"fmt"

	"stickynote/database"
	"stickynote/model"

	"stickynote-desktop/localauth"
)

// LocalLogin 本地单用户会话（P0-A 桩语义，返回值与 /auth/login 同形）。
//
// v21.140 修复：`username` 不再恒为桩值 "local"。桌面登录成功后前端会调 `/auth/login`
// 建立"本地前端会话"，而该端点在桌面被映射到这里 —— 原先硬编码 local 会把**远端账号名**
// 覆盖掉，于是侧边栏（AppSidebar/MainLayout 显示 auth.user.username）一直显示 local，
// 与用户实际登录的账号无关。现在改为：**已连远端（有设备档案）时用档案里的用户名**，
// 离线单机（无档案）时仍回落 "local"。
//
// role 恒为 "user"：桌面壳不提供管理后台面（admin 菜单不出现在桌面构建），
// 因此不需要也不应把远端角色透出到前端授权判定。
func (l *LocalService) LocalLogin() map[string]any {
	l.clearFolderUnlocks() // v2.3.0：新登录会话从锁定态开始
	username := "local"
	if p, err := localauth.Load(database.DB); err == nil && p.Username != "" {
		username = p.Username
	}
	return map[string]any{
		"access_token":  "local-desktop-session",
		"refresh_token": "local-desktop-session",
		"user": map[string]any{
			"id": 1, "username": username, "role": "user", "status": "active",
		},
	}
}

// SetupStatus 桌面端恒已初始化（本地库自带 seed 用户）。
func (l *LocalService) SetupStatus() map[string]any { return map[string]any{"needs_setup": false} }

// ListTags 与 GET /notes/tags 同源（adapter 包 {tags}）。
func (l *LocalService) ListTags() ([]string, error) {
	return dbReadGuard(func() ([]string, error) { return model.GetAllTags(l.userID, l.folderGrantSet()) })
}

// CreateTag v2.7.3 新建独立标签（与 POST /api/notes/tags 同构）。
func (l *LocalService) CreateTag(name string) (string, error) {
	created, err := l.notes.CreateTag(l.userID, name, l.folderGrantSet())
	if err == nil {
		wakeScheduler()
	}
	return created, err
}

// MoveTag v2.7.3 调整标签顺序（与 PUT /api/notes/tags/move 同构）。
func (l *LocalService) MoveTag(tag, position string) ([]string, error) {
	tags, err := l.notes.MoveTag(l.userID, tag, position, l.folderGrantSet())
	if err == nil {
		wakeScheduler()
	}
	return tags, err
}

// RenameTag v2.7.2 标签重命名（与 PUT /api/notes/tags 同构；v2.7.3 支持空显式标签重命名并同步目录）。
func (l *LocalService) RenameTag(oldTag, newTag string) (int, error) {
	updated, err := l.notes.RenameTag(l.userID, oldTag, newTag, l.folderGrantSet())
	if err == nil {
		wakeScheduler()
	}
	return updated, err
}

// DeleteTag v2.7.2 标签删除（与 DELETE /api/notes/tags 同构；v2.7.3 支持空显式标签删除并同步目录）。
func (l *LocalService) DeleteTag(tag string) (int, error) {
	updated, err := l.notes.DeleteTag(l.userID, tag, l.folderGrantSet())
	if err == nil {
		wakeScheduler()
	}
	return updated, err
}

// GetPublicConfig 与 GET /public-config 同源（model.GetPublicConfigs 键集一致）。
func (l *LocalService) GetPublicConfig() (map[string]string, error) {
	return dbReadGuard(func() (map[string]string, error) {
		cfg, err := model.GetPublicConfigs()
		if err != nil {
			return nil, err
		}
		// 与 handler/config.go 同形：键未落库时补默认 0（永久保留），前端无需再猜
		if _, ok := cfg["trash_retention_days"]; !ok {
			cfg["trash_retention_days"] = "0"
		}
		return cfg, nil
	})
}

// GetQuota 复刻 handler.GetQuota 的键与默认（notes_limit/storage_limit_mb 0=不限如实返回）。
// P1-1：整段为只读组合查询，外包统一超时护栏。
func (l *LocalService) GetQuota() (map[string]any, error) {
	return dbReadGuard(func() (map[string]any, error) {
		notesCount, err := model.CountActiveNotes(l.userID)
		if err != nil {
			return nil, err
		}
		notesLimit := 1000
		if v, err := model.GetConfig("max_notes_per_user"); err == nil {
			if n, ok := atoiAllow0(v); ok {
				notesLimit = n
			}
		}
		storageBytes, err := model.SumUploadSizeByUser(l.userID)
		if err != nil {
			return nil, err
		}
		storageLimitMB := 1024
		if v, err := model.GetConfig("max_storage_mb_per_user"); err == nil {
			if n, ok := atoiAllow0(v); ok {
				storageLimitMB = n
			}
		}
		return map[string]any{
			"notes_count": notesCount, "notes_limit": notesLimit,
			"storage_bytes": storageBytes, "storage_limit_mb": storageLimitMB,
		}, nil
	})
}

func atoiAllow0(s string) (int, bool) {
	var n int
	if _, err := fmt.Sscanf(s, "%d", &n); err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// ---- 回收站（形状逐项对齐 handler/note_trash.go） ----

func (l *LocalService) ListTrash(page, pageSize int) (*model.NoteListResponse, error) {
	return dbReadGuard(func() (*model.NoteListResponse, error) {
		return model.ListTrashedNotes(l.userID, page, pageSize, l.folderGrantSet())
	})
}

func (l *LocalService) TrashStats() (map[string]any, error) {
	return dbReadGuard(func() (map[string]any, error) {
		count, uploadBytes, err := model.GetTrashStats(l.userID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"count": count, "upload_bytes": uploadBytes}, nil
	})
}

func (l *LocalService) RestoreNote(id int64) (map[string]any, error) {
	if err := l.notes.RestoreNote(id, l.userID); err != nil {
		return nil, err
	}
	folder := "我的笔记" // v21.107 P2-9：恢复去向（原夹已删时模型层已置 NULL=默认）
	if name, ferr := model.GetNoteFolderName(id); ferr == nil && name != "" {
		folder = name
	}
	// v2.3.0：与 handler/note_trash.go 同形——恢复到锁定文件夹时提示需解锁查看（A-15 契约）
	locked, _ := model.FolderLockedForNote(id, l.userID, l.folderGrantSet())
	wakeScheduler() // v2.8.2-1：恢复变更入队后立刻触发同步
	return map[string]any{"message": "已恢复", "folder": folder, "folder_locked": locked}, nil
}

func (l *LocalService) PermanentDeleteNote(id int64) (map[string]any, error) {
	// 与服务端同纪律：附件清单读取失败即停止删除（v21.69 P1-01 fail-closed）。
	filenames, err := database.ListNoteUploads(id)
	if err != nil {
		return nil, err
	}
	// PURGE payload 与本地物理删除由 App Facade 在同一事务内完成。
	if err := l.notes.PermanentDelete(id, l.userID); err != nil {
		return nil, err
	}
	if len(filenames) > 0 {
		database.DeleteOrphanUploadFiles(l.uploadDir, filenames, l.userID)
	}
	wakeScheduler() // 变更入队后立刻触发同步（与 DeleteNote/MoveNote 同纪律）
	return map[string]any{"message": "已彻底删除"}, nil
}

func (l *LocalService) EmptyTrash() (map[string]any, error) {
	// ID、PURGE payload、附件清单与本地物理删除由 App Facade 同事务完成。
	deleted, uploadNames, err := l.notes.EmptyTrash(l.userID)
	if err != nil {
		return nil, err
	}
	if len(uploadNames) > 0 {
		database.DeleteOrphanUploadFiles(l.uploadDir, uploadNames, l.userID)
	}
	if deleted > 0 {
		wakeScheduler()
	}
	return map[string]any{"message": "回收站已清空", "deleted": deleted}, nil
}

// ---- 批量 / 复制（对齐 handler 响应键） ----

func (l *LocalService) BatchDelete(ids []int64) (map[string]any, error) {
	// v2.8.2-1：错误不再静默吞掉返 200；删除成功立即唤醒同步调度器。
	deleted, err := l.notes.BatchDeleteNotes(l.userID, ids)
	if err != nil {
		return nil, err
	}
	if deleted > 0 {
		wakeScheduler()
	}
	return map[string]any{
		"message": fmt.Sprintf("已删除 %d 篇笔记", deleted),
		"deleted": deleted, "total": len(ids),
	}, nil
}

func (l *LocalService) CopyNote(id int64, folderID *int64) (*model.Note, error) {
	if err := l.ensureFolderUnlocked(folderID); err != nil {
		return nil, err
	}
	note, err := l.notes.CopyNoteToFolder(id, l.userID, folderID)
	if err != nil {
		return nil, err
	}
	wakeScheduler() // v2.8.2-1：复制变更入队后立刻触发同步
	return note, nil
}
