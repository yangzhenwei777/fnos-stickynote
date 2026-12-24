package model

import (
	"database/sql"
	"path/filepath"
	"strings"
	"time"

	"stickynote/database"
)

// UploadMeta uploads 表完整元数据行（含通用附件字段）。
type UploadMeta struct {
	Filename     string
	UserID       int64
	Size         int64
	SHA256       string
	OriginalName string
	MimeType     string
	Ext          string
	IsAttachment bool
	CreatedAt    time.Time
}

// AttachmentItem GET /api/attachments 返回的单条附件视图。
type AttachmentItem struct {
	Filename     string    `json:"filename"`
	URL          string    `json:"url"`
	OriginalName string    `json:"original_name"`
	Size         int64     `json:"size"`
	MimeType     string    `json:"mime_type"`
	Ext          string    `json:"ext"`
	IsAttachment bool      `json:"is_attachment"`
	CreatedAt    time.Time `json:"created_at"`
	RefCount     int       `json:"ref_count"`
}

// RecordUploadWithMeta 带完整附件元数据与权威 sha256 落库（历史 RecordUpload/RecordUploadHashed 保持兼容）。
func RecordUploadWithMeta(filename string, userID int64, size int64, sha256, originalName, mimeType, ext string, isAttachment bool) error {
	isAtt := 0
	if isAttachment {
		isAtt = 1
	}
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(filename))
	}
	_, err := database.DB.Exec(
		`INSERT OR IGNORE INTO uploads
			(filename, user_id, size, sha256, original_name, mime_type, ext, is_attachment)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		filename, userID, size, sha256, originalName, mimeType, ext, isAtt,
	)
	return err
}

// GetUploadRecord 读取单条上传文件的完整元数据；不存在返回 sql.ErrNoRows。
func GetUploadRecord(filename string) (*UploadMeta, error) {
	var m UploadMeta
	var isAtt int
	err := database.DB.QueryRow(
		`SELECT filename, user_id, size, COALESCE(sha256, ''), COALESCE(original_name, ''),
		        COALESCE(mime_type, ''), COALESCE(ext, ''), COALESCE(is_attachment, 0), created_at
		 FROM uploads WHERE filename = ?`,
		filename,
	).Scan(&m.Filename, &m.UserID, &m.Size, &m.SHA256, &m.OriginalName, &m.MimeType, &m.Ext, &isAtt, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	m.IsAttachment = isAtt != 0
	if m.Ext == "" {
		m.Ext = strings.ToLower(filepath.Ext(m.Filename))
	}
	return &m, nil
}

// ListAttachmentsByUser 查询当前用户的上传附件列表；noteID 非 nil 时先校验笔记归属再仅返回该笔记引用项。
func ListAttachmentsByUser(userID int64, noteID *int64) ([]AttachmentItem, error) {
	var (
		rows *sql.Rows
		err  error
	)
	if noteID != nil {
		var exists int
		if err = database.DB.QueryRow(
			"SELECT 1 FROM notes WHERE id = ? AND user_id = ?",
			*noteID, userID,
		).Scan(&exists); err != nil {
			return nil, err
		}
		rows, err = database.DB.Query(
			`SELECT u.filename, COALESCE(u.original_name, ''), u.size, COALESCE(u.mime_type, ''),
			        COALESCE(u.ext, ''), COALESCE(u.is_attachment, 0), u.created_at,
			        (SELECT COUNT(*) FROM note_uploads nu2 WHERE nu2.filename = u.filename) AS ref_count
			 FROM uploads u
			 JOIN note_uploads nu ON nu.filename = u.filename
			 WHERE u.user_id = ? AND nu.note_id = ?
			 ORDER BY u.created_at DESC, u.id DESC`,
			userID, *noteID,
		)
	} else {
		rows, err = database.DB.Query(
			`SELECT u.filename, COALESCE(u.original_name, ''), u.size, COALESCE(u.mime_type, ''),
			        COALESCE(u.ext, ''), COALESCE(u.is_attachment, 0), u.created_at,
			        (SELECT COUNT(*) FROM note_uploads nu2 WHERE nu2.filename = u.filename) AS ref_count
			 FROM uploads u
			 WHERE u.user_id = ?
			 ORDER BY u.created_at DESC, u.id DESC`,
			userID,
		)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]AttachmentItem, 0)
	for rows.Next() {
		var it AttachmentItem
		var isAtt int
		if err := rows.Scan(
			&it.Filename, &it.OriginalName, &it.Size, &it.MimeType,
			&it.Ext, &isAtt, &it.CreatedAt, &it.RefCount,
		); err != nil {
			return nil, err
		}
		it.URL = "/uploads/" + it.Filename
		it.IsAttachment = isAtt != 0
		if it.Ext == "" {
			it.Ext = strings.ToLower(filepath.Ext(it.Filename))
		}
		if it.OriginalName == "" {
			it.OriginalName = it.Filename
		}
		if it.MimeType == "" {
			it.MimeType = fallbackLegacyMIME(it.Ext)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// CountUploadRefs 统计指定附件在 note_uploads 中的引用笔记数；excludeNoteID 非 nil 时排除该笔记。
func CountUploadRefs(filename string, excludeNoteID *int64) (int, error) {
	var cnt int
	var err error
	if excludeNoteID != nil {
		err = database.DB.QueryRow(
			"SELECT COUNT(*) FROM note_uploads WHERE filename = ? AND note_id != ?",
			filename, *excludeNoteID,
		).Scan(&cnt)
	} else {
		err = database.DB.QueryRow(
			"SELECT COUNT(*) FROM note_uploads WHERE filename = ?",
			filename,
		).Scan(&cnt)
	}
	return cnt, err
}

// DeleteUploadRecord 事务内删除附件关联与 uploads 归属记录。
func DeleteUploadRecord(filename string, userID int64) error {
	tx, err := database.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM note_uploads WHERE filename = ?", filename); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM uploads WHERE filename = ? AND user_id = ?", filename, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func fallbackLegacyMIME(ext string) string {
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png", ".apng":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	default:
		return "application/octet-stream"
	}
}
