package main

import (
	"encoding/json"
	"errors"

	"stickynote/model"
)

// GetUserPreference 读取当前用户跨端偏好：
// 已绑定服务端且在线时优先拉取远端最新值并回写本地 SQLite 缓存；离线或未绑定时自动降级读本地缓存。
func (l *LocalService) GetUserPreference(key string) (map[string]any, error) {
	if !model.ValidatePreferenceKey(key) {
		return nil, errors.New("无效的偏好键名")
	}
	if cl, _, err := l.shareRemoteClient(); err == nil && cl != nil {
		if remoteVal, rerr := cl.GetUserPreference(key); rerr == nil {
			if encoded, merr := json.Marshal(remoteVal); merr == nil {
				_ = model.SetUserPreference(l.userID, key, string(encoded))
			}
			return map[string]any{"key": key, "value": remoteVal}, nil
		}
	}
	raw, err := dbReadGuard(func() (string, error) {
		v, ok, e := model.GetUserPreference(l.userID, key)
		if !ok {
			return "", e
		}
		return v, e
	})
	if err != nil {
		return nil, err
	}
	if raw == "" {
		return map[string]any{"key": key, "value": nil}, nil
	}
	var val any
	if err := json.Unmarshal([]byte(raw), &val); err != nil {
		return map[string]any{"key": key, "value": nil}, nil
	}
	return map[string]any{"key": key, "value": val}, nil
}

// SetUserPreference 保存当前用户跨端偏好：
// 先写入本地 SQLite 缓存，若已绑定服务端且在线则同步推送到远端 NAS（远端暂不可达不阻断本地保存）。
func (l *LocalService) SetUserPreference(key string, value any) (map[string]any, error) {
	if !model.ValidatePreferenceKey(key) {
		return nil, errors.New("无效的偏好键名")
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if err := model.SetUserPreference(l.userID, key, string(encoded)); err != nil {
		return nil, err
	}
	if cl, _, err := l.shareRemoteClient(); err == nil && cl != nil {
		_, _ = cl.SetUserPreference(key, value)
	}
	return map[string]any{"key": key, "value": value}, nil
}
