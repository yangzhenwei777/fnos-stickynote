package main

// O8 桌面 2FA 体验优化：记录本机最近一次两步验证时间与设备名（不含任何凭据或密钥）。
// 落盘位置：<profile>/auth-meta.json（0600，原子替换），零 SQLite schema 变更、跨代保留。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

const authMetaFile = "auth-meta.json"

type authMeta struct {
	LastTOTPVerifiedAt string `json:"last_totp_verified_at,omitempty"`
	LastTOTPUsername   string `json:"last_totp_username,omitempty"`
	LastTOTPServerURL  string `json:"last_totp_server_url,omitempty"`
	LastTOTPDeviceName string `json:"last_totp_device_name,omitempty"`
}

func currentDeviceName() string {
	if h, err := os.Hostname(); err == nil {
		if s := strings.TrimSpace(h); s != "" {
			return s
		}
	}
	return "Windows 桌面端"
}

func readAuthMeta(profileDir string) (authMeta, bool) {
	var m authMeta
	if strings.TrimSpace(profileDir) == "" {
		return m, false
	}
	b, err := os.ReadFile(filepath.Join(profileDir, authMetaFile))
	if err != nil {
		return m, false
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return authMeta{}, false
	}
	return m, m.LastTOTPVerifiedAt != ""
}

func writeAuthMeta(profileDir string, m authMeta) {
	if strings.TrimSpace(profileDir) == "" {
		return
	}
	_ = os.MkdirAll(profileDir, 0700)
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return
	}
	dst := filepath.Join(profileDir, authMetaFile)
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		return
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
	}
}
