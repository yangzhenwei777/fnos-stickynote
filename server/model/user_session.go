package model

import (
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"stickynote/database"
)

// SessionOnlineWindow 最近活跃在此时间窗口内判定为「在线」。
const SessionOnlineWindow = 2 * time.Minute

const (
	sessionCacheTTL    = 15 * time.Second
	sessionTouchWindow = 45 * time.Second
)

// UserSession 单台设备的登录会话（主键 = family_id，一次登录对应一行）。
type UserSession struct {
	FamilyID      string `json:"family_id"`
	UserID        int64  `json:"user_id,omitempty"`
	DeviceID      string `json:"device_id,omitempty"`
	DeviceName    string `json:"device_name"`
	ClientType    string `json:"client_type"` // "web" | "desktop"
	Platform      string `json:"platform"`
	UserAgent     string `json:"user_agent,omitempty"`
	IPAddress     string `json:"ip_address"`
	CreatedAt     int64  `json:"created_at"`
	LastActiveAt  int64  `json:"last_active_at"`
	ExpiresAt     int64  `json:"expires_at"`
	RevokedAt     *int64 `json:"revoked_at,omitempty"`
	RevokedReason string `json:"revoked_reason,omitempty"`
	Online        bool   `json:"online"`
	IsCurrent     bool   `json:"is_current"`
}

type sessionCacheEntry struct {
	userID    int64
	expiresAt int64
	cachedAt  time.Time
}

var (
	sessionActiveCache sync.Map // familyID -> sessionCacheEntry
	sessionTouchCache  sync.Map // familyID -> int64 (last touch unix sec)
)

// InvalidateSessionCache 立即清除指定会话的活跃缓存（下线/登出即时生效）。
func InvalidateSessionCache(familyID string) {
	if familyID == "" {
		return
	}
	sessionActiveCache.Delete(familyID)
	sessionTouchCache.Delete(familyID)
}

// InvalidateUserSessionCache 清除某用户在内存中的全部会话活跃缓存。
func InvalidateUserSessionCache(userID int64) {
	sessionActiveCache.Range(func(k, v any) bool {
		if entry, ok := v.(sessionCacheEntry); ok && entry.userID == userID {
			sessionActiveCache.Delete(k)
			sessionTouchCache.Delete(k)
		}
		return true
	})
}

// CreateUserSession 登录或存量会话首次迁移时写入设备会话记录。
func CreateUserSession(s *UserSession) error {
	if s == nil || s.FamilyID == "" {
		return errors.New("invalid user session")
	}
	now := time.Now().Unix()
	if s.CreatedAt == 0 {
		s.CreatedAt = now
	}
	if s.LastActiveAt == 0 {
		s.LastActiveAt = now
	}
	if s.ClientType == "" {
		s.ClientType = "web"
	}
	_, err := database.DB.Exec(`
		INSERT OR REPLACE INTO user_sessions
		(family_id, user_id, device_id, device_name, client_type, platform, user_agent, ip_address, created_at, last_active_at, expires_at, revoked_at, revoked_reason)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, '')`,
		s.FamilyID, s.UserID, s.DeviceID, s.DeviceName, s.ClientType, s.Platform, s.UserAgent, s.IPAddress,
		s.CreatedAt, s.LastActiveAt, s.ExpiresAt,
	)
	if err == nil {
		sessionActiveCache.Store(s.FamilyID, sessionCacheEntry{
			userID:    s.UserID,
			expiresAt: s.ExpiresAt,
			cachedAt:  time.Now(),
		})
	}
	return err
}

// IsSessionActive 检查会话族是否处于有效活跃态（未吊销、未过期且归属匹配）。
// 使用短 TTL 内存缓存降低鉴权热路径查库压力，吊销操作会立即清除对应缓存。
func IsSessionActive(familyID string, userID int64) (bool, error) {
	if familyID == "" {
		return false, nil
	}
	now := time.Now()
	nowUnix := now.Unix()
	if v, ok := sessionActiveCache.Load(familyID); ok {
		entry := v.(sessionCacheEntry)
		if entry.userID == userID && entry.expiresAt > nowUnix && now.Sub(entry.cachedAt) < sessionCacheTTL {
			return true, nil
		}
	}

	var dbUserID, expiresAt int64
	var revokedAt sql.NullInt64
	err := database.DB.QueryRow(
		`SELECT user_id, expires_at, revoked_at FROM user_sessions WHERE family_id = ?`,
		familyID,
	).Scan(&dbUserID, &expiresAt, &revokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		// 兼容存量升级会话：若 user_sessions 尚未建行，以 refresh_sessions 活跃态兜底
		alive, rerr := HasActiveRefreshSession(familyID)
		if rerr != nil {
			return false, rerr
		}
		return alive, nil
	}
	if err != nil {
		return false, fmt.Errorf("query user session: %w", err)
	}
	if dbUserID != userID || revokedAt.Valid || expiresAt <= nowUnix {
		sessionActiveCache.Delete(familyID)
		return false, nil
	}
	sessionActiveCache.Store(familyID, sessionCacheEntry{
		userID:    dbUserID,
		expiresAt: expiresAt,
		cachedAt:  now,
	})
	return true, nil
}

// TouchUserSessionActivity 节流更新最近活跃时间与 IP（同一会话 45s 内最多写库一次）。
func TouchUserSessionActivity(familyID, ip string) {
	if familyID == "" {
		return
	}
	nowUnix := time.Now().Unix()
	if v, ok := sessionTouchCache.Load(familyID); ok {
		if last, ok2 := v.(int64); ok2 && nowUnix-last < int64(sessionTouchWindow.Seconds()) {
			return
		}
	}
	sessionTouchCache.Store(familyID, nowUnix)
	if ip != "" {
		_, _ = database.DB.Exec(
			`UPDATE user_sessions SET last_active_at = ?, ip_address = ? WHERE family_id = ? AND revoked_at IS NULL`,
			nowUnix, ip, familyID,
		)
	} else {
		_, _ = database.DB.Exec(
			`UPDATE user_sessions SET last_active_at = ? WHERE family_id = ? AND revoked_at IS NULL`,
			nowUnix, familyID,
		)
	}
}

// EnsureOrExtendUserSession 刷新令牌成功后续期会话（若存量会话缺行则自动补建）。
func EnsureOrExtendUserSession(s *UserSession) error {
	if s == nil || s.FamilyID == "" {
		return nil
	}
	nowUnix := time.Now().Unix()
	res, err := database.DB.Exec(
		`UPDATE user_sessions SET expires_at = ?, last_active_at = ?, ip_address = CASE WHEN ? != '' THEN ? ELSE ip_address END WHERE family_id = ? AND revoked_at IS NULL`,
		s.ExpiresAt, nowUnix, s.IPAddress, s.IPAddress, s.FamilyID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		// 存量升级前的会话首次刷新，补建记录以便出现在设备管理列表
		s.CreatedAt = nowUnix
		s.LastActiveAt = nowUnix
		return CreateUserSession(s)
	}
	sessionActiveCache.Store(s.FamilyID, sessionCacheEntry{
		userID:    s.UserID,
		expiresAt: s.ExpiresAt,
		cachedAt:  time.Now(),
	})
	sessionTouchCache.Store(s.FamilyID, nowUnix)
	return nil
}

// ListActiveUserSessions 列出指定用户当前所有活跃（未吊销且未过期）的登录设备。
func ListActiveUserSessions(userID int64, currentFamilyID string) ([]*UserSession, error) {
	nowUnix := time.Now().Unix()
	rows, err := database.DB.Query(`
		SELECT family_id, user_id, device_id, device_name, client_type, platform, ip_address, created_at, last_active_at, expires_at
		FROM user_sessions
		WHERE user_id = ? AND revoked_at IS NULL AND expires_at > ?
		ORDER BY last_active_at DESC, created_at DESC`,
		userID, nowUnix,
	)
	if err != nil {
		return nil, fmt.Errorf("list active user sessions: %w", err)
	}
	defer rows.Close()

	onlineCutoff := nowUnix - int64(SessionOnlineWindow.Seconds())
	list := make([]*UserSession, 0)
	for rows.Next() {
		var s UserSession
		if err := rows.Scan(
			&s.FamilyID, &s.UserID, &s.DeviceID, &s.DeviceName, &s.ClientType,
			&s.Platform, &s.IPAddress, &s.CreatedAt, &s.LastActiveAt, &s.ExpiresAt,
		); err != nil {
			return nil, err
		}
		s.IsCurrent = currentFamilyID != "" && s.FamilyID == currentFamilyID
		s.Online = s.IsCurrent || s.LastActiveAt >= onlineCutoff
		list = append(list, &s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

// RevokeUserSession 事务内吊销单个设备会话（同时作废 Access 与 Refresh）。
func RevokeUserSession(userID int64, familyID, reason string) (bool, error) {
	if familyID == "" {
		return false, nil
	}
	tx, err := database.DB.Begin()
	if err != nil {
		return false, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	nowUnix := time.Now().Unix()
	res1, err := tx.Exec(
		`UPDATE user_sessions SET revoked_at = ?, revoked_reason = ? WHERE family_id = ? AND user_id = ? AND revoked_at IS NULL`,
		nowUnix, reason, familyID, userID,
	)
	if err != nil {
		return false, err
	}
	n1, _ := res1.RowsAffected()

	res2, err := tx.Exec(
		`UPDATE refresh_sessions SET revoked_at = ? WHERE family_id = ? AND user_id = ? AND revoked_at IS NULL`,
		nowUnix, familyID, userID,
	)
	if err != nil {
		return false, err
	}
	n2, _ := res2.RowsAffected()

	if err := tx.Commit(); err != nil {
		return false, err
	}
	committed = true
	InvalidateSessionCache(familyID)
	return n1 > 0 || n2 > 0, nil
}

// RevokeOtherUserSessions 吊销该用户除当前会话外的所有其他活跃设备。
func RevokeOtherUserSessions(userID int64, keepFamilyID, reason string) (int64, error) {
	tx, err := database.DB.Begin()
	if err != nil {
		return 0, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	nowUnix := time.Now().Unix()
	res, err := tx.Exec(
		`UPDATE user_sessions SET revoked_at = ?, revoked_reason = ? WHERE user_id = ? AND family_id != ? AND revoked_at IS NULL`,
		nowUnix, reason, userID, keepFamilyID,
	)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()

	if _, err := tx.Exec(
		`UPDATE refresh_sessions SET revoked_at = ? WHERE user_id = ? AND family_id != ? AND revoked_at IS NULL`,
		nowUnix, userID, keepFamilyID,
	); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	committed = true

	// 清除除当前会话外该用户的缓存
	sessionActiveCache.Range(func(k, v any) bool {
		if entry, ok := v.(sessionCacheEntry); ok && entry.userID == userID {
			if fam, ok2 := k.(string); ok2 && fam != keepFamilyID {
				sessionActiveCache.Delete(k)
				sessionTouchCache.Delete(k)
			}
		}
		return true
	})
	return n, nil
}

// RevokeAllUserSessions 吊销该用户全部设备会话（改密/重置/禁用时随 BumpTokenVersion 调用）。
func RevokeAllUserSessions(userID int64, reason string) error {
	nowUnix := time.Now().Unix()
	_, err := database.DB.Exec(
		`UPDATE user_sessions SET revoked_at = ?, revoked_reason = ? WHERE user_id = ? AND revoked_at IS NULL`,
		nowUnix, reason, userID,
	)
	InvalidateUserSessionCache(userID)
	return err
}

// CleanupExpiredUserSessions 清理过期或已吊销超过 30 天的历史设备会话记录。
func CleanupExpiredUserSessions() (int64, error) {
	nowUnix := time.Now().Unix()
	revokedCutoff := nowUnix - 30*24*3600
	res, err := database.DB.Exec(
		`DELETE FROM user_sessions WHERE expires_at < ? OR (revoked_at IS NOT NULL AND revoked_at < ?)`,
		nowUnix, revokedCutoff,
	)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}
