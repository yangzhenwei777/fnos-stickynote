package main

import (
	"errors"
	"strings"

	"stickynote-desktop/localauth"
	"stickynote-desktop/synclocal"
	"stickynote/database"
)

var errShareNotLinked = errors.New("SHARE_NOT_LINKED: 请先在「账号与设备」中连接服务端后再管理我的分享")

func (l *LocalService) shareRemoteClient() (*synclocal.Client, string, error) {
	ok, err := ensureAccess(l.uploadDir)
	if err != nil {
		return nil, "", err
	}
	if !ok {
		return nil, "", errShareNotLinked
	}
	w := workerPtr()
	if w == nil || w.AccessToken() == "" {
		return nil, "", errShareNotLinked
	}
	profile, err := localauth.Load(database.DB)
	if err != nil || strings.TrimSpace(profile.ServerURL) == "" {
		return nil, "", errShareNotLinked
	}
	serverURL := strings.TrimRight(strings.TrimSpace(profile.ServerURL), "/")
	cl := synclocal.NewClient(serverURL, w.AccessToken(), profile.DeviceID)
	return cl, serverURL, nil
}

// ListMyShares 桌面端个人中心【我的分享】：代理请求已绑定服务端的 GET /api/shares。
func (l *LocalService) ListMyShares() (map[string]any, error) {
	cl, serverURL, err := l.shareRemoteClient()
	if err != nil {
		return nil, err
	}
	shares, err := cl.ListUserShares()
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"shares":     shares,
		"server_url": serverURL,
	}, nil
}

// UpdateMyShare 桌面端个人中心【我的分享】：实时修改附件下载开关。
func (l *LocalService) UpdateMyShare(shareID int64, allowAttachmentDownload bool) (map[string]any, error) {
	cl, _, err := l.shareRemoteClient()
	if err != nil {
		return nil, err
	}
	return cl.UpdateUserShare(shareID, allowAttachmentDownload)
}

// RevokeMyShare 桌面端个人中心【我的分享】：立即取消分享。
func (l *LocalService) RevokeMyShare(shareID int64) (map[string]any, error) {
	cl, _, err := l.shareRemoteClient()
	if err != nil {
		return nil, err
	}
	if err := cl.RevokeUserShare(shareID); err != nil {
		return nil, err
	}
	return map[string]any{"message": "已撤销"}, nil
}

func (l *LocalService) localNoteSyncID(noteID int64) (string, error) {
	return dbReadGuard(func() (string, error) {
		var syncID string
		var encrypted int
		err := database.DB.QueryRow(
			"SELECT COALESCE(sync_id, ''), is_encrypted FROM notes WHERE id = ? AND user_id = ? AND deleted_at IS NULL",
			noteID, l.userID,
		).Scan(&syncID, &encrypted)
		if err != nil {
			return "", errors.New("笔记不存在")
		}
		if encrypted != 0 {
			return "", errors.New("加密笔记不支持分享链接")
		}
		if strings.TrimSpace(syncID) == "" {
			return "", errors.New("该笔记尚未同步至服务端，请先完成同步后再分享")
		}
		return strings.TrimSpace(syncID), nil
	})
}

// CreateNoteShare 桌面端为单篇笔记创建分享链接（代理服务端 by-sync 接口）。
func (l *LocalService) CreateNoteShare(noteID int64, expiresInDays int, allowAttachmentDownload bool) (map[string]any, error) {
	syncID, err := l.localNoteSyncID(noteID)
	if err != nil {
		return nil, err
	}
	cl, serverURL, err := l.shareRemoteClient()
	if err != nil {
		return nil, err
	}
	res, err := cl.CreateNoteShareBySyncID(syncID, expiresInDays, allowAttachmentDownload)
	if err != nil {
		return nil, err
	}
	if res == nil {
		res = map[string]any{}
	}
	res["server_url"] = serverURL
	return res, nil
}

// ListNoteShares 桌面端列出单篇笔记的分享链接。
func (l *LocalService) ListNoteShares(noteID int64) (map[string]any, error) {
	syncID, err := l.localNoteSyncID(noteID)
	if err != nil {
		return nil, err
	}
	cl, serverURL, err := l.shareRemoteClient()
	if err != nil {
		return nil, err
	}
	shares, err := cl.ListNoteSharesBySyncID(syncID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"shares":     shares,
		"server_url": serverURL,
	}, nil
}

// RevokeNoteShare 桌面端撤销单篇笔记的指定分享链接。
func (l *LocalService) RevokeNoteShare(noteID int64, shareID int64) (map[string]any, error) {
	syncID, err := l.localNoteSyncID(noteID)
	if err != nil {
		return nil, err
	}
	cl, _, err := l.shareRemoteClient()
	if err != nil {
		return nil, err
	}
	if err := cl.RevokeNoteShareBySyncID(syncID, shareID); err != nil {
		return nil, err
	}
	return map[string]any{"message": "已撤销"}, nil
}
