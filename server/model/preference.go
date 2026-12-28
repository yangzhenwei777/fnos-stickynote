package model

import (
	"database/sql"
	"errors"
	"regexp"

	"stickynote/database"
)

var prefKeyPattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{1,64}$`)

// ErrInvalidPreferenceKey 表示偏好键名非法。
var ErrInvalidPreferenceKey = errors.New("invalid preference key")

// ValidatePreferenceKey 校验偏好键名（仅允许 1~64 位字母、数字、下划线、点、短横线）。
func ValidatePreferenceKey(key string) bool {
	return prefKeyPattern.MatchString(key)
}

// GetUserPreference 读取指定用户的偏好值（JSON 字符串）；未找到时返回 found=false。
func GetUserPreference(userID int64, key string) (string, bool, error) {
	if !ValidatePreferenceKey(key) {
		return "", false, ErrInvalidPreferenceKey
	}
	var val string
	err := database.DB.QueryRow(
		"SELECT pref_value FROM user_preferences WHERE user_id = ? AND pref_key = ?",
		userID, key,
	).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

// SetUserPreference 写入或更新指定用户的偏好值（JSON 字符串）。
func SetUserPreference(userID int64, key, value string) error {
	if !ValidatePreferenceKey(key) {
		return ErrInvalidPreferenceKey
	}
	_, err := database.DB.Exec(
		`INSERT INTO user_preferences (user_id, pref_key, pref_value, updated_at)
		 VALUES (?, ?, ?, CURRENT_TIMESTAMP)
		 ON CONFLICT(user_id, pref_key) DO UPDATE SET
		   pref_value = excluded.pref_value,
		   updated_at = CURRENT_TIMESTAMP`,
		userID, key, value,
	)
	return err
}
