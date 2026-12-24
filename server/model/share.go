package model

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"stickynote/database"
)

var (
	ErrShareNotFound  = errors.New("share not found")
	ErrShareEncrypted = errors.New("encrypted note cannot be shared")
	ErrShareDisabled  = errors.New("share link disabled")
)

const (
	DefaultShareDays = 7
	MaxShareDays     = 30
)

type NoteShare struct {
	ID                      int64      `json:"id"`
	NoteID                  int64      `json:"note_id"`
	NoteTitle               string     `json:"note_title,omitempty"`
	Token                   string     `json:"token,omitempty"`
	AllowAttachmentDownload bool       `json:"allow_attachment_download"`
	ExpiresAt               time.Time  `json:"expires_at"`
	CreatedAt               time.Time  `json:"created_at"`
	RevokedAt               *time.Time `json:"revoked_at,omitempty"`
	LastAccessAt            *time.Time `json:"last_access_at,omitempty"`
	AccessCount             int64      `json:"access_count"`
}

type SharedNote struct {
	NoteID                  int64     `json:"-"`
	UserID                  int64     `json:"-"`
	Title                   string    `json:"title"`
	Content                 string    `json:"content"`
	Tags                    string    `json:"tags,omitempty"`
	UpdatedAt               time.Time `json:"updated_at"`
	AllowAttachmentDownload bool      `json:"allow_attachment_download"`
}

func shareTokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func ShareLinksEnabled() bool {
	v, err := GetConfig("share_enabled")
	if err != nil {
		return true
	}
	return v != "false"
}

func CreateNoteShare(userID, noteID int64, days int, allowDownloadOpt ...bool) (*NoteShare, string, error) {
	if !ShareLinksEnabled() {
		return nil, "", ErrShareDisabled
	}
	if days < 1 || days > MaxShareDays {
		days = DefaultShareDays
	}
	allowDownload := len(allowDownloadOpt) > 0 && allowDownloadOpt[0]
	allowInt := 0
	if allowDownload {
		allowInt = 1
	}
	var encrypted int
	err := database.DB.QueryRow(
		"SELECT is_encrypted FROM notes WHERE id = ? AND user_id = ? AND deleted_at IS NULL",
		noteID, userID,
	).Scan(&encrypted)
	if err != nil {
		return nil, "", err
	}
	if encrypted == 1 {
		return nil, "", ErrShareEncrypted
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	expires := time.Now().UTC().Add(time.Duration(days) * 24 * time.Hour)
	res, err := database.DB.Exec(
		"INSERT INTO note_shares (note_id, user_id, token_hash, token, allow_attachment_download, expires_at) VALUES (?, ?, ?, ?, ?, ?)",
		noteID, userID, shareTokenHash(token), token, allowInt, expires.Format("2006-01-02 15:04:05"),
	)
	if err != nil {
		return nil, "", err
	}
	id, _ := res.LastInsertId()
	return &NoteShare{
		ID:                      id,
		NoteID:                  noteID,
		Token:                   token,
		AllowAttachmentDownload: allowDownload,
		ExpiresAt:               expires,
		CreatedAt:               time.Now(),
	}, token, nil
}

func ListNoteShares(userID, noteID int64) ([]NoteShare, error) {
	rows, err := database.DB.Query(
		"SELECT id, note_id, token, allow_attachment_download, expires_at, created_at, revoked_at, last_access_at, access_count "+
			"FROM note_shares WHERE user_id = ? AND note_id = ? ORDER BY created_at DESC, id DESC",
		userID, noteID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []NoteShare{}
	for rows.Next() {
		var (
			s        NoteShare
			allowInt int
			revoked  sql.NullTime
			lastSeen sql.NullTime
		)
		if err := rows.Scan(&s.ID, &s.NoteID, &s.Token, &allowInt, &s.ExpiresAt, &s.CreatedAt, &revoked, &lastSeen, &s.AccessCount); err != nil {
			return nil, err
		}
		s.AllowAttachmentDownload = allowInt != 0
		if revoked.Valid {
			t := revoked.Time
			s.RevokedAt = &t
		}
		if lastSeen.Valid {
			t := lastSeen.Time
			s.LastAccessAt = &t
		}
		items = append(items, s)
	}
	return items, nil
}

// ListActiveUserShares 列出当前用户所有正在生效中的分享链接（个人中心【我的分享】）。
func ListActiveUserShares(userID int64) ([]NoteShare, error) {
	rows, err := database.DB.Query(
		"SELECT s.id, s.note_id, n.title, s.token, s.allow_attachment_download, s.expires_at, s.created_at, s.last_access_at, s.access_count "+
			"FROM note_shares s JOIN notes n ON n.id = s.note_id "+
			"LEFT JOIN note_folders f ON f.id = n.folder_id AND f.user_id = n.user_id "+
			"WHERE s.user_id = ? AND s.revoked_at IS NULL AND s.expires_at > CURRENT_TIMESTAMP "+
			"AND n.deleted_at IS NULL AND n.is_encrypted = 0 AND COALESCE(f.is_encrypted, 0) = 0 "+
			"ORDER BY s.created_at DESC, s.id DESC",
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []NoteShare{}
	for rows.Next() {
		var (
			s        NoteShare
			allowInt int
			lastSeen sql.NullTime
		)
		if err := rows.Scan(&s.ID, &s.NoteID, &s.NoteTitle, &s.Token, &allowInt, &s.ExpiresAt, &s.CreatedAt, &lastSeen, &s.AccessCount); err != nil {
			return nil, err
		}
		s.AllowAttachmentDownload = allowInt != 0
		if lastSeen.Valid {
			t := lastSeen.Time
			s.LastAccessAt = &t
		}
		items = append(items, s)
	}
	return items, nil
}

// UpdateUserShareAttachmentDownload 实时更新单条生效中分享链接的附件下载权限。
func UpdateUserShareAttachmentDownload(userID, shareID int64, allow bool) error {
	allowInt := 0
	if allow {
		allowInt = 1
	}
	res, err := database.DB.Exec(
		"UPDATE note_shares SET allow_attachment_download = ? "+
			"WHERE id = ? AND user_id = ? AND revoked_at IS NULL AND expires_at > CURRENT_TIMESTAMP",
		allowInt, shareID, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// RevokeUserShare 按用户 ID 与分享 ID 立即撤销分享链接（个人中心【我的分享】）。
func RevokeUserShare(userID, shareID int64) error {
	res, err := database.DB.Exec(
		"UPDATE note_shares SET revoked_at = CURRENT_TIMESTAMP WHERE id = ? AND user_id = ? AND revoked_at IS NULL",
		shareID, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func RevokeNoteShare(userID, noteID, shareID int64) error {
	res, err := database.DB.Exec(
		"UPDATE note_shares SET revoked_at = CURRENT_TIMESTAMP WHERE id = ? AND note_id = ? AND user_id = ? AND revoked_at IS NULL",
		shareID, noteID, userID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func resolveShareToken(token string, countAccess bool) (*SharedNote, error) {
	if !ShareLinksEnabled() {
		return nil, ErrShareNotFound
	}
	if len(token) < 20 || len(token) > 100 {
		return nil, ErrShareNotFound
	}
	var (
		note     SharedNote
		shareID  int64
		allowInt int
	)
	err := database.DB.QueryRow(
		"SELECT s.id, n.id, n.user_id, n.title, n.content, n.tags, n.updated_at, s.allow_attachment_download "+
			"FROM note_shares s JOIN notes n ON n.id = s.note_id "+
			"LEFT JOIN note_folders f ON f.id = n.folder_id AND f.user_id = n.user_id "+
			"WHERE s.token_hash = ? AND s.revoked_at IS NULL AND s.expires_at > CURRENT_TIMESTAMP "+
			"AND n.deleted_at IS NULL AND n.is_encrypted = 0 AND COALESCE(f.is_encrypted, 0) = 0",
		shareTokenHash(token),
	).Scan(&shareID, &note.NoteID, &note.UserID, &note.Title, &note.Content, &note.Tags, &note.UpdatedAt, &allowInt)
	if err == sql.ErrNoRows {
		return nil, ErrShareNotFound
	}
	if err != nil {
		return nil, err
	}
	note.AllowAttachmentDownload = allowInt != 0
	if countAccess {
		_, _ = database.DB.Exec(
			"UPDATE note_shares SET last_access_at = CURRENT_TIMESTAMP, access_count = access_count + 1 WHERE id = ?",
			shareID,
		)
	}
	return &note, nil
}

func ResolveShareToken(token string) (*SharedNote, error) {
	return resolveShareToken(token, true)
}

// ResolveShareTokenReadOnly 仅校验分享有效性并读取最新权限，不递增 access_count（用于图片/视频/附件子资源请求）。
func ResolveShareTokenReadOnly(token string) (*SharedNote, error) {
	return resolveShareToken(token, false)
}

// GetNoteIDBySyncID 按跨端 sync_id 与用户 ID 定位服务端笔记 ID（桌面端分享代理用）。
func GetNoteIDBySyncID(syncID string, userID int64) (int64, error) {
	var id int64
	err := database.DB.QueryRow(
		"SELECT id FROM notes WHERE sync_id = ? AND user_id = ? AND deleted_at IS NULL",
		syncID, userID,
	).Scan(&id)
	return id, err
}
