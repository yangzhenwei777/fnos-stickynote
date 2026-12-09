//go:build windows

package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const webView2ClientGUID = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

// detectSystemWebView2Version 探测 Windows 本机已安装的 WebView2 Evergreen 版本。
// 遵循微软官方文档口径查 EdgeUpdate Clients 注册表项，读不到时回退扫描系统目录。
func detectSystemWebView2Version() string {
	type regProbe struct {
		root registry.Key
		path string
	}
	probes := []regProbe{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
		{registry.CURRENT_USER, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
	}
	for _, p := range probes {
		k, err := registry.OpenKey(p.root, p.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		pv, _, err := k.GetStringValue("pv")
		_ = k.Close()
		pv = strings.TrimSpace(pv)
		if err == nil && pv != "" && pv != "0.0.0.0" {
			return pv
		}
	}

	// 兜底：若受策略限制读不到注册表，按标准安装路径探测。
	for _, base := range []string{
		os.Getenv("ProgramFiles(x86)"),
		os.Getenv("ProgramFiles"),
		os.Getenv("LOCALAPPDATA"),
	} {
		if base == "" {
			continue
		}
		appDir := filepath.Join(base, "Microsoft", "EdgeWebView", "Application")
		if v := findInstalledWebView2InDir(appDir); v != "" {
			return v
		}
	}
	return ""
}

func findInstalledWebView2InDir(appDir string) string {
	ents, err := os.ReadDir(appDir)
	if err != nil {
		return ""
	}
	var vers []string
	for _, e := range ents {
		if !e.IsDir() || !looksLikeWebView2Version(e.Name()) {
			continue
		}
		if fi, serr := os.Stat(filepath.Join(appDir, e.Name(), "msedgewebview2.exe")); serr == nil && !fi.IsDir() {
			vers = append(vers, e.Name())
		}
	}
	if len(vers) == 0 {
		return ""
	}
	sort.Strings(vers)
	return vers[len(vers)-1]
}
