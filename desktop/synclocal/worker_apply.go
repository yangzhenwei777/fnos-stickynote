package synclocal

// worker_apply.go —— Worker 拉取变更落库实现（笔记/文件夹/文件夹排序，TD-012 拆分，零行为变化）。

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"stickynote/app"
	"stickynote/htmltext"
	"stickynote/model"
	"stickynote/syncspec"
	"strings"
	"time"
)

type payloadIn struct {
	SyncID       string     `json:"sync_id"`
	Title        string     `json:"title"`
	Content      string     `json:"content"`
	Tags         string     `json:"tags"`
	IsEncrypted  bool       `json:"is_encrypted"`
	Hash         string     `json:"encrypt_password_hash"`
	Encrypted    string     `json:"encrypted_content"`
	CreatedAt    *time.Time `json:"created_at,omitempty"`
	UpdatedAt    *time.Time `json:"updated_at,omitempty"`
	DeletedAt    *string    `json:"deleted_at"`
	Version      int64      `json:"version"`
	FolderSyncID *string    `json:"folder_sync_id"`
	IsPinned     *bool      `json:"is_pinned,omitempty"`
	PinnedAt     *time.Time `json:"pinned_at,omitempty"`
	Refs         []struct {
		Filename string `json:"filename"`
		Sha256   string `json:"sha256"`
		Size     int64  `json:"size"`
	} `json:"attachment_refs"`
}

// ⭐ v21.214（211c 实机·web 端移动笔记桌面端不同步）解析目标文件夹。
//
// 定罪（读服务端链路逐层坐实）：
//
//	handler/note_move.go:74 → app.NewServerNoteService(0).MoveNoteToFolder
//	→ app/note_service.go:228 `finishWriteTx(..., "UPDATE", ...)`
//	→ server/changelog BuildNotePayload：payload 带的是 **`folder_sync_id`**
//	  （LEFT JOIN note_folders 取 f.sync_id），**不是** folder_id。
//	⇒ 语义上「我的笔记」（folder_id IS NULL）时 `folder_sync_id` 为 **nil**，
//	  自定义文件夹时为该文件夹的 sync_id。桌面端据 `folder_sync_id` 反查本地 id。
//
// 原实现的缺陷（第 444-450 行）：
//
//	if p.FolderSyncID != nil && *p.FolderSyncID != "" {
//	    if err := ...Scan(&fid); err == nil { folderID = &fid }
//	}                       // ← err != nil 时**静默吞掉**，folderID 保持 nil
//
// 后果：① 反查失败（本地还没收到那个 FOLDER change，sync_id 尚不存在）
// → folderID=nil → **UPDATE 把笔记写回「我的笔记」**，移动被静默撤销；
// ② 与 CREATE 分支语义混淆 —— nil 既可能是"真的没有文件夹"，也可能是"查不到"，
// 两者不可区分。**这是"web 移动 → 桌面不同步"的直接机制**。
//
// 修法：把「查不到」与「本就没有」区分开。
//
//	· payload 带 FolderSyncID 但本地查不到 ⇒ 说明**依赖的文件夹还没落地**
//	  （FOLDER change 排在本次 NOTE 之后到达，或本地漏收）。此时**必须记账并跳过**
//	  本条 change —— 若照旧写 nil，等于把用户的移动无声地撤销。
//	  跳过不是丢数据：cursor 不推进（返回错误让本轮中止），下一轮 FOLDER 先落地后
//	  这条 NOTE 会被重新拉到并正确应用。
//	· payload 不带 FolderSyncID ⇒ 权威语义「我的笔记」，落 nil 是正确的。
func resolveNoteFolderID(tx *sql.Tx, p payloadIn) (*int64, error) {
	if p.FolderSyncID == nil || *p.FolderSyncID == "" {
		return nil, nil // 权威语义：不在任何文件夹 =「我的笔记」
	}
	var fid int64
	switch err := tx.QueryRow(`SELECT id FROM note_folders WHERE sync_id = ?`, *p.FolderSyncID).Scan(&fid); {
	case err == nil:
		return &fid, nil
	case errors.Is(err, sql.ErrNoRows):
		// v21.214：本地尚无此文件夹。**记账 + 中止本条**，绝不静默写 nil。
		return nil, fmt.Errorf("folder_sync_id %s 未落地（本地缺该文件夹）：拒绝应用本条 change，"+
			"避免把用户的移动静默撤销为「我的笔记」", *p.FolderSyncID)
	default:
		return nil, fmt.Errorf("查 folder_sync_id %s 失败: %w", *p.FolderSyncID, err)
	}
}
func (w *Worker) applyNoteChange(tx *sql.Tx, ch syncspec.ChangeDTO) error {
	var p payloadIn
	if err := json.Unmarshal(ch.Payload, &p); err != nil || p.SyncID == "" {
		return fmt.Errorf("bad change payload @%d", ch.ChangeSeq)
	}
	// v21.214：文件夹解析失败即中止本条（不再静默写 nil 把移动撤销掉）。
	folderID, ferr := resolveNoteFolderID(tx, p)
	if ferr != nil {
		return fmt.Errorf("change @%d (note %s): %w", ch.ChangeSeq, p.SyncID, ferr)
	}
	var existID int64
	err := tx.QueryRow(`SELECT id FROM notes WHERE sync_id = ?`, p.SyncID).Scan(&existID)
	missing := errors.Is(err, sql.ErrNoRows)
	if err != nil && !missing {
		return err
	}
	switch ch.Operation {
	case "CREATE", "UPDATE":
		if missing {
			pinVal := 0
			var pinAt any = nil
			if p.IsPinned != nil && *p.IsPinned {
				pinVal = 1
				if p.PinnedAt != nil && !p.PinnedAt.IsZero() {
					pinAt = syncspec.FormatSQLiteUTC(*p.PinnedAt)
				} else {
					pinAt = syncspec.FormatSQLiteUTC(time.Now().UTC())
				}
			}
			nowStr := syncspec.FormatSQLiteUTC(time.Now().UTC())
			createdAtStr := nowStr
			if p.CreatedAt != nil && !p.CreatedAt.IsZero() {
				createdAtStr = syncspec.FormatSQLiteUTC(*p.CreatedAt)
			} else if p.UpdatedAt != nil && !p.UpdatedAt.IsZero() {
				createdAtStr = syncspec.FormatSQLiteUTC(*p.UpdatedAt)
			}
			updatedAtStr := createdAtStr
			if p.UpdatedAt != nil && !p.UpdatedAt.IsZero() {
				updatedAtStr = syncspec.FormatSQLiteUTC(*p.UpdatedAt)
			}
			res, ierr := tx.Exec(`INSERT INTO notes (user_id, title, content, content_text, tags,
					is_encrypted, encrypt_password_hash, encrypted_content, folder_id, sync_id, version, is_pinned, pinned_at, created_at, updated_at)
				VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				p.Title, p.Content, htmltext.ToText(p.Content), p.Tags, p.IsEncrypted, p.Hash, p.Encrypted,
				folderID, p.SyncID, ch.ServerVersion, pinVal, pinAt, createdAtStr, updatedAtStr)
			if ierr != nil {
				return ierr
			}
			existID, _ = res.LastInsertId()
		} else {
			// 旧载荷缺 is_pinned 时保留本地现状，避免覆盖置顶态。
			var curPin int
			var curPinAt sql.NullTime
			if qerr := tx.QueryRow(`SELECT COALESCE(is_pinned, 0), pinned_at FROM notes WHERE id = ?`, existID).Scan(&curPin, &curPinAt); qerr != nil {
				return qerr
			}
			pinVal := curPin
			var pinAt any
			if curPinAt.Valid {
				pinAt = syncspec.FormatSQLiteUTC(curPinAt.Time)
			}
			if p.IsPinned != nil {
				if *p.IsPinned {
					pinVal = 1
					if p.PinnedAt != nil && !p.PinnedAt.IsZero() {
						pinAt = syncspec.FormatSQLiteUTC(*p.PinnedAt)
					} else if pinAt == nil {
						pinAt = syncspec.FormatSQLiteUTC(time.Now().UTC())
					}
				} else {
					pinVal = 0
					pinAt = nil
				}
			}
			if p.DeletedAt != nil {
				// §56 回收站行重指向类 UPDATE：payload 携带 deleted_at，应用端必须保持墓碑态
				// （无条件 deleted_at=NULL 会把回收站笔记复活——批次2 修复）。
				if p.UpdatedAt != nil && !p.UpdatedAt.IsZero() {
					if _, ierr := tx.Exec(`UPDATE notes SET title=?, content=?, content_text=?, tags=?, is_encrypted=?,
							encrypt_password_hash=?, encrypted_content=?, folder_id=?, version=?, deleted_at=?,
							is_pinned=0, pinned_at=NULL, updated_at=? WHERE id=?`,
						p.Title, p.Content, htmltext.ToText(p.Content), p.Tags, p.IsEncrypted, p.Hash, p.Encrypted,
						folderID, ch.ServerVersion, *p.DeletedAt, syncspec.FormatSQLiteUTC(*p.UpdatedAt), existID); ierr != nil {
						return ierr
					}
				} else {
					if _, ierr := tx.Exec(`UPDATE notes SET title=?, content=?, content_text=?, tags=?, is_encrypted=?,
							encrypt_password_hash=?, encrypted_content=?, folder_id=?, version=?, deleted_at=?,
							is_pinned=0, pinned_at=NULL, updated_at=CURRENT_TIMESTAMP WHERE id=?`,
						p.Title, p.Content, htmltext.ToText(p.Content), p.Tags, p.IsEncrypted, p.Hash, p.Encrypted,
						folderID, ch.ServerVersion, *p.DeletedAt, existID); ierr != nil {
						return ierr
					}
				}
			} else if p.UpdatedAt != nil && !p.UpdatedAt.IsZero() {
				if _, ierr := tx.Exec(`UPDATE notes SET title=?, content=?, content_text=?, tags=?, is_encrypted=?,
						encrypt_password_hash=?, encrypted_content=?, folder_id=?, version=?, deleted_at=NULL,
						is_pinned=?, pinned_at=?, updated_at=? WHERE id=?`,
					p.Title, p.Content, htmltext.ToText(p.Content), p.Tags, p.IsEncrypted, p.Hash, p.Encrypted,
					folderID, ch.ServerVersion, pinVal, pinAt, syncspec.FormatSQLiteUTC(*p.UpdatedAt), existID); ierr != nil {
					return ierr
				}
			} else {
				if _, ierr := tx.Exec(`UPDATE notes SET title=?, content=?, content_text=?, tags=?, is_encrypted=?,
						encrypt_password_hash=?, encrypted_content=?, folder_id=?, version=?, deleted_at=NULL,
						is_pinned=?, pinned_at=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`,
					p.Title, p.Content, htmltext.ToText(p.Content), p.Tags, p.IsEncrypted, p.Hash, p.Encrypted,
					folderID, ch.ServerVersion, pinVal, pinAt, existID); ierr != nil {
					return ierr
				}
			}
		}
		if terr := model.SyncNoteTagsTx(tx, existID, p.Tags); terr != nil {
			return terr
		}
		if terr := model.EnsureUserTagsForNoteTx(tx, 1, p.Tags); terr != nil {
			return terr
		}
		if _, uerr := tx.Exec(`DELETE FROM note_uploads WHERE note_id = ?`, existID); uerr != nil {
			return uerr
		}
		for _, ref := range p.Refs {
			// uploads 父行必须先于 note_uploads 引用存在（v21.71 起真 FK；批次 6 走查
			// 坐实：他机图片笔记首次 pull 因缺父行整事务 FK 失败——批次 3 集成工装最小
			// DDL 无 FK 掩盖）。同本地已自传同名件：OR IGNORE 保既有 sha/status。
			if _, ierr := tx.Exec(`INSERT OR IGNORE INTO uploads (filename, user_id, size, sha256, status)
				VALUES (?, 1, ?, ?, 'attached')`, ref.Filename, ref.Size, ref.Sha256); ierr != nil {
				return ierr
			}
			// 2.7.8-2：尽力回填通用非图片附件元数据（兼容最小测试工装 DDL 不含扩展列的场景）。
			if ext := strings.ToLower(filepath.Ext(ref.Filename)); ext != "" {
				if mime, isAtt, ok := app.CanonicalUploadMIME(ext); ok {
					isAttInt := 0
					if isAtt {
						isAttInt = 1
					}
					_, _ = tx.Exec(`UPDATE uploads
						SET mime_type = CASE WHEN mime_type = '' THEN ? ELSE mime_type END,
							ext = CASE WHEN ext = '' THEN ? ELSE ext END,
							is_attachment = CASE WHEN is_attachment = 0 THEN ? ELSE is_attachment END
						WHERE filename = ?`, mime, ext, isAttInt, ref.Filename)
				}
			}
			if _, ierr := tx.Exec(`INSERT OR IGNORE INTO note_uploads (note_id, filename) VALUES (?, ?)`,
				existID, ref.Filename); ierr != nil {
				return ierr
			}
		}
		// P1 批次3：refs 入下载队列（同事务；本地已有且哈希一致直接 OK 免重下）。
		refs := make([]syncspec.AttachmentRef, 0, len(p.Refs))
		for _, r := range p.Refs {
			refs = append(refs, syncspec.AttachmentRef{Filename: r.Filename, Sha256: r.Sha256, Size: r.Size})
		}
		if err := QueueAttachmentsFromRefs(tx, w.AttachDir, refs); err != nil {
			return err
		}
	case "DELETE":
		if !missing {
			if _, derr := tx.Exec(`UPDATE notes SET deleted_at = CURRENT_TIMESTAMP, is_pinned = 0, pinned_at = NULL, version = ? WHERE id = ?`,
				ch.ServerVersion, existID); derr != nil {
				return derr
			}
		}
	case "RESTORE":
		if !missing {
			if _, derr := tx.Exec(`UPDATE notes SET deleted_at = NULL, trash_upload_bytes = 0, version = ? WHERE id = ?`,
				ch.ServerVersion, existID); derr != nil {
				return derr
			}
		}
	case syncspec.OperationPurge:
		// E7（2026-09-23）：服务端永久删（彻底删/清空回收站）——本地**物理清理**该行，
		// 撤销其实体全部未收账 op，并把 open 冲突自动收口（远端已永久消失，人工处置无意义）。
		// 若本地仍有未推送改动，冲突记录保留 local_payload 供「另存副本」找回内容。
		if !missing {
			var pend int
			if err := tx.QueryRow(`SELECT COUNT(*) FROM sync_outbox
				WHERE entity_sync_id = ? AND status IN ('PENDING','SENDING','FAILED')`,
				ch.EntitySyncID).Scan(&pend); err != nil {
				return err
			}
			if pend > 0 {
				var localP string
				_ = tx.QueryRow(`SELECT payload FROM sync_outbox WHERE entity_sync_id = ?
					ORDER BY seq DESC LIMIT 1`, ch.EntitySyncID).Scan(&localP)
				if err := addConflict(tx, *ch.EntitySyncID, "NOTE", "PURGE", "ENTITY_GONE",
					localP, "", 0, ch.ServerVersion); err != nil {
					return err
				}
				if _, err := tx.Exec(`UPDATE sync_conflicts SET status='resolved',
					resolution='remote-purged', resolved_at=CURRENT_TIMESTAMP
					WHERE entity_sync_id = ? AND status='open'`, ch.EntitySyncID); err != nil {
					return err
				}
			}
			if _, derr := tx.Exec(`UPDATE sync_outbox SET status='ACKED',
				last_error='dropped-by-remote-purge', updated_at=CURRENT_TIMESTAMP
				WHERE entity_sync_id = ? AND status IN ('PENDING','SENDING','FAILED')`,
				ch.EntitySyncID); derr != nil {
				return derr
			}
			if _, derr := tx.Exec(`UPDATE sync_conflicts SET status='resolved',
				resolution='remote-purged', resolved_at=CURRENT_TIMESTAMP
				WHERE entity_sync_id = ? AND status='open'`, ch.EntitySyncID); derr != nil {
				return derr
			}
			if _, derr := tx.Exec(`DELETE FROM notes WHERE id = ?`, existID); derr != nil {
				return derr
			}
		}
	}
	return nil
}

// FolderLockChangedHook v2.3.0：拉取到文件夹锁定态变化时通知桌面端清理本进程解锁授权。
// 由 main 包注入（synclocal 不反向依赖 LocalService）；测试可为 nil。
var FolderLockChangedHook func(folderID int64, encrypted bool)

// applyFolderChange FOLDER CREATE/UPDATE/DELETE 应用（批次2，§18）。
// DELETE 时本地引用该夹的笔记（含回收站行）统一改指默认文件夹（与服务端 §56 语义同构）。
func (w *Worker) applyFolderChange(tx *sql.Tx, ch syncspec.ChangeDTO) error {
	var p syncspec.FolderPayload
	if err := json.Unmarshal(ch.Payload, &p); err != nil || p.SyncID == "" {
		return fmt.Errorf("bad folder payload @%d", ch.ChangeSeq)
	}
	var existID int64
	err := tx.QueryRow(`SELECT id FROM note_folders WHERE sync_id = ?`, p.SyncID).Scan(&existID)
	missing := errors.Is(err, sql.ErrNoRows)
	if err != nil && !missing {
		return err
	}
	switch ch.Operation {
	case "CREATE", "UPDATE":
		// v2.7.1 二级/三级文件夹：解析 parent_sync_id（缺失父夹即报错中止本条，待父先落地后重试）
		var parentID *int64
		hasParentField := p.ParentSyncID != nil
		if hasParentField && *p.ParentSyncID != "" {
			var pid int64
			if perr := tx.QueryRow(`SELECT id FROM note_folders WHERE sync_id = ?`, *p.ParentSyncID).Scan(&pid); perr != nil {
				if errors.Is(perr, sql.ErrNoRows) {
					return fmt.Errorf("folder %s parent_sync_id %s 未落地，延后重试", p.SyncID, *p.ParentSyncID)
				}
				return perr
			}
			parentID = &pid
		}
		encrypted := false
		hash := ""
		if p.IsEncrypted != nil {
			encrypted = *p.IsEncrypted
		}
		if p.EncryptPasswordHash != nil {
			hash = *p.EncryptPasswordHash
		}
		if missing {
			res, ierr := tx.Exec(`INSERT INTO note_folders (user_id, parent_id, name, sort_order, sync_id, version, is_encrypted, encrypt_password_hash)
				VALUES (1, ?, ?, ?, ?, ?, ?, ?)`,
				parentID, p.Name, p.SortOrder, p.SyncID, ch.ServerVersion, boolToInt(encrypted), hash)
			if ierr != nil {
				return ierr
			}
			existID, _ = res.LastInsertId()
		} else {
			// 旧服务端/旧载荷缺字段 → 保留本地现状，绝不能覆盖为未加密或误清 parent_id。
			if !hasParentField || p.IsEncrypted == nil || p.EncryptPasswordHash == nil {
				var curPid sql.NullInt64
				var curEnc int
				var curHash string
				if qerr := tx.QueryRow(`SELECT parent_id, is_encrypted, encrypt_password_hash FROM note_folders WHERE id = ?`, existID).
					Scan(&curPid, &curEnc, &curHash); qerr != nil {
					return qerr
				}
				if !hasParentField && curPid.Valid && curPid.Int64 > 0 {
					v := curPid.Int64
					parentID = &v
				}
				if p.IsEncrypted == nil {
					encrypted = curEnc != 0
					if p.EncryptPasswordHash == nil {
						hash = curHash
					}
				}
			}
			if !encrypted {
				hash = ""
			}
			if _, uerr := tx.Exec(`UPDATE note_folders SET parent_id = ?, name = ?, sort_order = ?, version = ?, is_encrypted = ?, encrypt_password_hash = ? WHERE id = ?`,
				parentID, p.Name, p.SortOrder, ch.ServerVersion, boolToInt(encrypted), hash, existID); uerr != nil {
				return uerr
			}
		}
		if FolderLockChangedHook != nil {
			FolderLockChangedHook(existID, encrypted)
		}
	case "DELETE":
		if !missing {
			if _, uerr := tx.Exec(`UPDATE notes SET folder_id = NULL WHERE folder_id = ?`, existID); uerr != nil {
				return uerr
			}
			if _, derr := tx.Exec(`DELETE FROM note_folders WHERE id = ?`, existID); derr != nil {
				return derr
			}
			if FolderLockChangedHook != nil {
				FolderLockChangedHook(existID, false)
			}
		}
	}
	return nil
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// applyFolderOrder 集合级重排应用：按权威版本表重写 sort_order/version（单调不回退）。
// 未知 sync_id 的 UPDATE 影响 0 行自然跳过（本地未同步到的夹由各自事件补齐）。
func (w *Worker) applyFolderOrder(tx *sql.Tx, op syncspec.FolderOrderPayload) error {
	for i, vr := range op.Versions {
		if _, err := tx.Exec(`UPDATE note_folders SET sort_order = ?, version = ? WHERE sync_id = ? AND version <= ?`,
			i+1, vr.Version, vr.SyncID, vr.Version); err != nil {
			return err
		}
	}
	for i, sid := range op.Order {
		if i < len(op.Versions) {
			continue
		}
		if _, err := tx.Exec(`UPDATE note_folders SET sort_order = ? WHERE sync_id = ?`, i+1, sid); err != nil {
			return err
		}
	}
	return nil
}
