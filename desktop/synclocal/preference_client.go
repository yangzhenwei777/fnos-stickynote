package synclocal

import (
	"fmt"
	"net/http"
	"net/url"
)

// GetUserPreference GET /api/user/preferences/:key：读取服务端当前账号的跨端偏好。
func (cl *Client) GetUserPreference(key string) (any, error) {
	var resp struct {
		Key   string `json:"key"`
		Value any    `json:"value"`
	}
	path := fmt.Sprintf("/api/user/preferences/%s", url.PathEscape(key))
	if err := cl.do(http.MethodGet, path, nil, &resp); err != nil {
		return nil, err
	}
	return resp.Value, nil
}

// SetUserPreference PUT /api/user/preferences/:key：保存当前账号的跨端偏好到服务端。
func (cl *Client) SetUserPreference(key string, value any) (any, error) {
	var resp struct {
		Key   string `json:"key"`
		Value any    `json:"value"`
	}
	path := fmt.Sprintf("/api/user/preferences/%s", url.PathEscape(key))
	if err := cl.do(http.MethodPut, path, map[string]any{"value": value}, &resp); err != nil {
		return nil, err
	}
	return resp.Value, nil
}
