package synclocal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"
)

func desktopPlatformLabel() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows 桌面端"
	case "darwin":
		return "macOS 桌面端"
	default:
		return "Linux 桌面端"
	}
}

func desktopHostName() string {
	h, err := os.Hostname()
	if err != nil || strings.TrimSpace(h) == "" {
		return "桌面客户端"
	}
	return strings.TrimSpace(h)
}

func applyDesktopMetaHeaders(req *http.Request, deviceID string) {
	req.Header.Set("X-Client-Type", "desktop")
	req.Header.Set("X-Client-Platform", desktopPlatformLabel())
	req.Header.Set("X-Device-Name", desktopHostName())
	if strings.TrimSpace(deviceID) != "" {
		req.Header.Set("X-Device-ID", strings.TrimSpace(deviceID))
	}
}

func classifyAuth401Error(body []byte) error {
	var resp struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(body, &resp) == nil && resp.Code == "SESSION_REVOKED" {
		return ErrSessionRevoked
	}
	return ErrAuthRevoked
}

// LogoutRemote 尽力通知服务端吊销当前桌面设备自身的会话族（短超时，离线不阻塞）。
func LogoutRemote(ctx context.Context, baseURL, accessToken, deviceID string) error {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" || strings.TrimSpace(accessToken) == "" {
		return nil
	}
	if ctx == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
	}
	cl := NewClient(baseURL, accessToken, deviceID)
	var resp map[string]any
	return cl.doWithContext(ctx, http.MethodPost, "/api/auth/logout", map[string]any{}, &resp)
}

// SessionCheck GET /api/auth/session-check：轻量会话存活与在线状态心跳。
func (cl *Client) SessionCheck(ctx context.Context) (map[string]any, error) {
	var resp map[string]any
	if err := cl.doWithContext(ctx, http.MethodGet, "/api/auth/session-check", nil, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// ListSessions GET /api/auth/sessions：获取当前账号下所有已登录设备。
func (cl *Client) ListSessions() (map[string]any, error) {
	var resp map[string]any
	if err := cl.do(http.MethodGet, "/api/auth/sessions", nil, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// RevokeSession DELETE /api/auth/sessions/:family_id：下线指定设备。
func (cl *Client) RevokeSession(familyID string) (map[string]any, error) {
	var resp map[string]any
	path := fmt.Sprintf("/api/auth/sessions/%s", url.PathEscape(strings.TrimSpace(familyID)))
	if err := cl.do(http.MethodDelete, path, nil, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// RevokeOtherSessions POST /api/auth/sessions/revoke-others：下线除当前设备外的其他所有设备。
func (cl *Client) RevokeOtherSessions() (map[string]any, error) {
	var resp map[string]any
	if err := cl.do(http.MethodPost, "/api/auth/sessions/revoke-others", map[string]any{}, &resp); err != nil {
		return nil, err
	}
	return resp, nil
}
