package synclocal

import (
	"fmt"
	"net/http"
	"net/url"
)

// ListUserShares GET /api/shares：获取当前账号正在生效中的全部分享链接。
func (cl *Client) ListUserShares() ([]map[string]any, error) {
	var resp struct {
		Shares []map[string]any `json:"shares"`
	}
	if err := cl.do(http.MethodGet, "/api/shares", nil, &resp); err != nil {
		return nil, err
	}
	if resp.Shares == nil {
		return []map[string]any{}, nil
	}
	return resp.Shares, nil
}

// UpdateUserShare PATCH /api/shares/:id：实时更新单条分享链接的附件下载权限。
func (cl *Client) UpdateUserShare(shareID int64, allowAttachmentDownload bool) (map[string]any, error) {
	var resp map[string]any
	body := map[string]any{"allow_attachment_download": allowAttachmentDownload}
	if err := cl.do(http.MethodPatch, fmt.Sprintf("/api/shares/%d", shareID), body, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// RevokeUserShare DELETE /api/shares/:id：立即撤销分享链接。
func (cl *Client) RevokeUserShare(shareID int64) error {
	var resp map[string]any
	return cl.do(http.MethodDelete, fmt.Sprintf("/api/shares/%d", shareID), nil, &resp)
}

// CreateNoteShareBySyncID POST /api/notes/by-sync/:sync_id/share：桌面端按 sync_id 创建分享链接。
func (cl *Client) CreateNoteShareBySyncID(syncID string, expiresInDays int, allowAttachmentDownload bool) (map[string]any, error) {
	var resp map[string]any
	body := map[string]any{
		"expires_in_days":           expiresInDays,
		"allow_attachment_download": allowAttachmentDownload,
	}
	path := fmt.Sprintf("/api/notes/by-sync/%s/share", url.PathEscape(syncID))
	if err := cl.do(http.MethodPost, path, body, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// ListNoteSharesBySyncID GET /api/notes/by-sync/:sync_id/shares：桌面端按 sync_id 查询单篇笔记分享列表。
func (cl *Client) ListNoteSharesBySyncID(syncID string) ([]map[string]any, error) {
	var resp struct {
		Shares []map[string]any `json:"shares"`
	}
	path := fmt.Sprintf("/api/notes/by-sync/%s/shares", url.PathEscape(syncID))
	if err := cl.do(http.MethodGet, path, nil, &resp); err != nil {
		return nil, err
	}
	if resp.Shares == nil {
		return []map[string]any{}, nil
	}
	return resp.Shares, nil
}

// RevokeNoteShareBySyncID DELETE /api/notes/by-sync/:sync_id/shares/:share_id：桌面端按 sync_id 撤销分享。
func (cl *Client) RevokeNoteShareBySyncID(syncID string, shareID int64) error {
	var resp map[string]any
	path := fmt.Sprintf("/api/notes/by-sync/%s/shares/%d", url.PathEscape(syncID), shareID)
	return cl.do(http.MethodDelete, path, nil, &resp)
}
