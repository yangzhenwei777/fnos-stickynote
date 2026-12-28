package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"stickynote-desktop/localauth"
	"stickynote-desktop/synclocal"
	"stickynote/database"
)

var errSessionNotLinked = errors.New("SESSION_NOT_LINKED: 请先在「账号与设备」中连接服务端后再管理登录设备")

func (l *LocalService) sessionRemoteClient() (*synclocal.Client, error) {
	ok, err := ensureAccess(l.uploadDir)
	if err != nil {
		if errors.Is(err, synclocal.ErrSessionRevoked) {
			l.handleSessionKicked("session-client-ensure-revoked")
		}
		return nil, err
	}
	if !ok {
		return nil, errSessionNotLinked
	}
	w := workerPtr()
	if w == nil || w.AccessToken() == "" {
		return nil, errSessionNotLinked
	}
	profile, err := localauth.Load(database.DB)
	if err != nil || strings.TrimSpace(profile.ServerURL) == "" {
		return nil, errSessionNotLinked
	}
	serverURL := strings.TrimRight(strings.TrimSpace(profile.ServerURL), "/")
	return synclocal.NewClient(serverURL, w.AccessToken(), profile.DeviceID), nil
}

// ListSessions 桌面端个人中心【设备管理】：代理查询服务端活跃设备列表。
func (l *LocalService) ListSessions() (map[string]any, error) {
	cl, err := l.sessionRemoteClient()
	if err != nil {
		return nil, err
	}
	res, err := cl.ListSessions()
	if err != nil {
		if errors.Is(err, synclocal.ErrSessionRevoked) {
			l.handleSessionKicked("list-sessions-revoked")
		}
		return nil, err
	}
	return res, nil
}

// RevokeSession 桌面端个人中心【设备管理】：下线指定设备。
// 若下线的是本机当前设备（is_self=true），同时清理本机凭据切换为离线未登录状态。
func (l *LocalService) RevokeSession(familyID string) (map[string]any, error) {
	cl, err := l.sessionRemoteClient()
	if err != nil {
		return nil, err
	}
	res, err := cl.RevokeSession(familyID)
	if err != nil {
		if errors.Is(err, synclocal.ErrSessionRevoked) {
			l.handleSessionKicked("revoke-session-revoked")
		}
		return nil, err
	}
	if isSelf, ok := res["is_self"].(bool); ok && isSelf {
		l.clearFolderUnlocks()
		if workerPtr() != nil {
			workerPtr().ClearToken()
		}
		l.sessionRestored = false
		l.sessionKicked = false
		_ = localauth.DropRefreshSealed(database.DB)
	}
	return res, nil
}

// RevokeOtherSessions 桌面端个人中心【设备管理】：一键下线除本机外的其他所有设备。
func (l *LocalService) RevokeOtherSessions() (map[string]any, error) {
	cl, err := l.sessionRemoteClient()
	if err != nil {
		return nil, err
	}
	res, err := cl.RevokeOtherSessions()
	if err != nil {
		if errors.Is(err, synclocal.ErrSessionRevoked) {
			l.handleSessionKicked("revoke-other-sessions-revoked")
		}
		return nil, err
	}
	return res, nil
}

// CheckRemoteSession 桌面端轻量在线心跳：检测当前设备是否被其他端下线，并刷新在线状态。
func (l *LocalService) CheckRemoteSession() (map[string]any, error) {
	w := workerPtr()
	if w == nil || w.AccessToken() == "" {
		return map[string]any{"active": false, "linked": false, "kicked": l.sessionKicked}, nil
	}
	profile, err := localauth.Load(database.DB)
	if err != nil || strings.TrimSpace(profile.ServerURL) == "" {
		return map[string]any{"active": false, "linked": false, "kicked": l.sessionKicked}, nil
	}
	cl := synclocal.NewClient(strings.TrimRight(strings.TrimSpace(profile.ServerURL), "/"), w.AccessToken(), profile.DeviceID)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	res, err := cl.SessionCheck(ctx)
	if err != nil {
		if errors.Is(err, synclocal.ErrSessionRevoked) {
			l.handleSessionKicked("heartbeat-session-revoked")
			return map[string]any{"active": false, "linked": true, "kicked": true}, nil
		}
		return map[string]any{"active": false, "linked": true, "kicked": false, "error": err.Error()}, nil
	}
	res["linked"] = true
	res["kicked"] = false
	return res, nil
}
